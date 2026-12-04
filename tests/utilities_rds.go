package test

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testRDS deploys ../examples/<variant>, checks its outputs, and tears it down.
//
// The work is split into stages, so you can skip any of them while iterating locally by setting
// SKIP_<stage>=true (the same convention as terratest's test-structure package):
//
//	SKIP_teardown=true go test -run TestLambdaExample ./...   # deploy + validate, keep resources
//	SKIP_deploy=true SKIP_teardown=true go test -run ...      # re-run validate against them
//	SKIP_deploy=true SKIP_validate=true go test -run ...      # tear them down
func testRDS(t *testing.T, variant string) {
	t.Parallel()

	terraformDir := fmt.Sprintf("../examples/%s", variant)

	var privateHostedZone string
	if variant != "no-dns" {
		// Passed through to Terraform from the environment as var.private_hosted_zone.
		privateHostedZone = os.Getenv("TF_VAR_private_hosted_zone")
		require.NotEmpty(t, privateHostedZone, "TF_VAR_private_hosted_zone must be set to run tests. e.g. 'export TF_VAR_private_hosted_zone=example.local'")
	}

	// Retry the transient failures terratest knows about, e.g. provider registry timeouts during init.
	terraformOptions := terraform.WithDefaultRetryableErrors(t, &terraform.Options{
		TerraformDir: terraformDir,
		LockTimeout:  "5m",
	})

	// t.Context() is canceled before cleanup functions run, so teardown gets a context of its own.
	t.Cleanup(func() {
		runStage(t, "teardown", func() {
			terraform.DestroyContext(t, context.WithoutCancel(t.Context()), terraformOptions)
		})
	})

	runStage(t, "deploy", func() {
		terraform.InitAndApplyContext(t, t.Context(), terraformOptions)
	})

	runStage(t, "validate", func() {
		validateRDS(t, terraformOptions, variant, privateHostedZone)

		if variant == "lambda" {
			validateLambda(t, terraformOptions, fmt.Sprintf("example-tf-rds-%s", variant))
		}
	})
}

// runStage runs fn unless SKIP_<name> is set.
func runStage(t *testing.T, name string, fn func()) {
	if os.Getenv("SKIP_"+name) != "" {
		t.Logf("SKIP_%s is set, skipping the %s stage", name, name)
		return
	}
	fn()
}

func validateRDS(t *testing.T, terraformOptions *terraform.Options, variant, privateHostedZone string) {
	ctx := t.Context()
	expectedName := fmt.Sprintf("example-tf-rds-%s", variant)

	// OutputRequired fails the test if the output is missing or empty.
	name := terraform.OutputRequiredContext(t, ctx, terraformOptions, "name")
	terraform.OutputRequiredContext(t, ctx, terraformOptions, "db_admin_password")
	terraform.OutputRequiredContext(t, ctx, terraformOptions, "db_admin_username")
	sgID := terraform.OutputRequiredContext(t, ctx, terraformOptions, "sg_id")
	readerSGID := terraform.OutputRequiredContext(t, ctx, terraformOptions, "reader_sg_id")
	dbClusterDNS := terraform.OutputRequiredContext(t, ctx, terraformOptions, "db_cluster_dns")

	assert.Contains(t, name, expectedName)

	// Only the proxy example sets create_reader_sg; everywhere else the reader shares sg_id.
	if variant == "proxy" {
		assert.NotEqual(t, sgID, readerSGID, "with create_reader_sg, reader_sg_id should be its own security group")
	} else {
		assert.Equal(t, sgID, readerSGID, "without create_reader_sg, reader_sg_id should equal sg_id")
	}

	if variant == "no-dns" {
		assert.Contains(t, dbClusterDNS, expectedName)
	} else {
		assert.Equal(t, fmt.Sprintf("%s-db.%s", expectedName, privateHostedZone), dbClusterDNS)
	}
}

func validateLambda(t *testing.T, terraformOptions *terraform.Options, expectedLambdaName string) {
	ctx := t.Context()

	lambdaName := terraform.OutputRequiredContext(t, ctx, terraformOptions, "lambda_name")
	assert.Equal(t, expectedLambdaName, lambdaName)

	// Picks up credentials and region from the environment / shared config (e.g. AWS_PROFILE).
	cfg, err := config.LoadDefaultConfig(ctx)
	require.NoError(t, err, "Failed to load AWS config")

	invokeOutput, err := lambda.NewFromConfig(cfg).Invoke(ctx, &lambda.InvokeInput{
		FunctionName: aws.String(lambdaName),
		LogType:      types.LogTypeTail,
	})
	require.NoError(t, err, "Failed to invoke Lambda")

	if invokeOutput.LogResult != nil {
		if logs, err := base64.StdEncoding.DecodeString(*invokeOutput.LogResult); err == nil {
			t.Logf("Lambda log tail:\n%s", logs)
		}
	}

	assert.Equal(t, int32(200), invokeOutput.StatusCode)

	// Invoke returns 200 even when the handler fails; the failure is only reported here.
	if invokeOutput.FunctionError != nil {
		t.Fatalf("Lambda returned %s error: %s", *invokeOutput.FunctionError, string(invokeOutput.Payload))
	}
}

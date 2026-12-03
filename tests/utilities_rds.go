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
)

func testRDS(t *testing.T, variant string) {
	t.Parallel()

	var privateHostedZone string

	if variant != "no-dns" {
		privateHostedZone = os.Getenv("TF_VAR_private_hosted_zone")

		if privateHostedZone == "" {
			t.Fatal("TF_VAR_private_hosted_zone must be set to run tests. e.g. 'export TF_VAR_private_hosted_zone=example.local'")
		}
	}

	terraformDir := fmt.Sprintf("../examples/%s", variant)

	terraformOptions := &terraform.Options{
		TerraformDir: terraformDir,
		LockTimeout:  "5m",
	}

	defer terraform.Destroy(t, terraformOptions)

	terraform.InitAndApply(t, terraformOptions)

	name := terraform.Output(t, terraformOptions, "name")
	DBAdminPassword := terraform.Output(t, terraformOptions, "db_admin_password")
	DBAdminUsername := terraform.Output(t, terraformOptions, "db_admin_username")
	DBClusterDNS := terraform.Output(t, terraformOptions, "db_cluster_dns")
	SGID := terraform.Output(t, terraformOptions, "sg_id")

	expectedName := fmt.Sprintf("example-tf-rds-%s", variant)

	var expectedDBClusterDNS string

	if variant == "no-dns" {
		partialExpectedDBClusterDNS := expectedName
		assert.Contains(t, DBClusterDNS, partialExpectedDBClusterDNS)
	} else {
		expectedDBClusterDNS = fmt.Sprintf("%s-db.%s", expectedName, privateHostedZone)
		assert.Equal(t, expectedDBClusterDNS, DBClusterDNS)
	}

	assert.Contains(t, name, expectedName)
	assert.NotEmpty(t, DBAdminPassword)
	assert.NotEmpty(t, DBAdminUsername)
	assert.NotEmpty(t, SGID)

	if variant == "lambda" {
		expectedLambdaName := expectedName
		lambdaName := terraform.Output(t, terraformOptions, "lambda_name")
		assert.Equal(t, expectedLambdaName, lambdaName)

		// Picks up credentials and region from the environment / shared config (e.g. AWS_PROFILE).
		cfg, err := config.LoadDefaultConfig(context.Background())
		if err != nil {
			t.Fatalf("Failed to load AWS config: %v", err)
		}

		lambdaClient := lambda.NewFromConfig(cfg)

		invokeOutput, err := lambdaClient.Invoke(context.Background(), &lambda.InvokeInput{
			FunctionName: aws.String(lambdaName),
			LogType:      types.LogTypeTail,
		})

		if err != nil {
			t.Fatalf("Failed to invoke Lambda: %v", err)
		}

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
}

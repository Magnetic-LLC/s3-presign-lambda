# s3-presign-lambda

## Overview

Use this Go microservice in AWS Lambda to generate presigned S3 URLs for media uploads. The handler processes API Gateway proxy requests, accepts a list of filenames, validates them, enforces concurrency limits, and returns presigned URLs.

## Lambda Environment Variables

The lambda takes advantage of several environment variable:

`S3_BUCKET` specifies the target S3 bucket where the presigned URLs will grant upload access. You can change this easily tp point the Lambda function to different buckets (e.g., for development, staging, or production environments) without modifying the code.

`VCPU_MEMORY_RATIO` represents the ratio of memory (in MB) allocated to a Lambda function for every 1 vCPU provisioned by AWS. The value 1769 signifies that for general-purpose Lambda functions (up to 3008MB), AWS provisions 1 vCPU for approximately every 1769 MB of memory configured; your Go code uses this ratio to estimate the number of available vCPUs based on the function's total memory, which then helps determine a default concurrency level.

`MAX_CONCURRENCY` overrides the function's internal parallelism for S3 presign operations; setting it to a positive integer enforces that specific limit, while setting it to -1 (or leaving it unset) directs the function to use its default concurrency, which is calculated based on the `VCPU_MEMORY_RATIO` and the function's allocated memory. This override is useful because it allows you to precisely control the Lambda function's internal parallelism for generating S3 presigned URLs. While the code calculates a default based on estimated vCPUs (using `VCPU_MEMORY_RATIO`), `MAX_CONCURRENCY` lets you fine-tune this for optimal performance, manage resource consumption, or prevent overwhelming downstream services, all without needing to recompile and redeploy the Lambda function. Setting it to -1 or leaving it unset uses the code's default calculation.

`AWS_EC2_METADATA_DISABLED=true` instructs the AWS SDK to skip attempting to retrieve credentials or region information from the EC2 Instance Metadata Service (IMDS); in a Lambda environment (which is not an EC2 instance), this can speed up SDK initialization during cold starts by preventing unnecessary network calls that would otherwise time out.

## Prerequisites

- Install Go (latest stable):

```bash
# Download from https://golang.org/dl/
go version
```

## Build & Deploy for Amazon Linux 2023 (ARM64)

Execute these commands in your project directory:

1. **Initialize Go module** (once):

   ```bash
   go mod init s3-presign-lambda
   go mod tidy
   ```
2. **Install dependencies**:

   ```bash
   go get \
   github.com/aws/aws-lambda-go/events@latest \
   github.com/aws/aws-lambda-go/lambda@latest \
   github.com/aws/aws-sdk-go-v2/aws@latest \
   github.com/aws/aws-sdk-go-v2/config@latest \
   github.com/aws/aws-sdk-go-v2/service/s3@latest
   go mod tidy
   ```
3. **Compile ARM64 binary** (name `bootstrap` for provided.al2023 runtime):

   ```bash
   GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
   go build -trimpath -ldflags "-s -w" -o bootstrap s3-presign-lambda.go
   ```
4. **Package for Lambda**:

   ```bash
   zip s3-presign-lambda-arm.zip bootstrap
   ```
5. **Deploy to Lambda**:

   ```bash
   aws lambda create-function \
   	--function-name s3-presign-lambda-dev \
   	--runtime provided.al2023 \
   	--architectures arm64 \
   	--role arn:aws:iam::YOUR_AWS_ACCOUNT_ID:role/YOUR_LAMBDA_EXECUTION_ROLE_NAME \
   	--handler bootstrap \
   	--zip-file fileb://s3-presign-lambda-arm.zip \
   	--timeout 5 \
   	--memory-size 128 \
   	--environment "Variables={S3_BUCKET=your-s3-bucket-name,VCPU_MEMORY_RATIO=1769,MAX_CONCURRENCY=50,AWS_EC2_METADATA_DISABLED=true}"
   ```

	Do the same for prod:

   ```bash
   aws lambda create-function \
   	--function-name s3-presign-lambda-prod \
   	--runtime provided.al2023 \
   	--architectures arm64 \
   	--role arn:aws:iam::YOUR_AWS_ACCOUNT_ID:role/YOUR_LAMBDA_EXECUTION_ROLE_NAME \
   	--handler bootstrap \
   	--zip-file fileb://s3-presign-lambda-arm.zip \
   	--timeout 5 \
   	--memory-size 128 \
   	--environment "Variables={S3_BUCKET=your-s3-bucket-name,VCPU_MEMORY_RATIO=1769,MAX_CONCURRENCY=50,AWS_EC2_METADATA_DISABLED=true}"
   ```

	If your lambdas already exist and you want to update them:

	```bash
	aws lambda update-function-code
		--function-name s3-presign-lambda-dev
		--zip-file fileb://s3-presign-lambda-arm.zip
		--publish

	aws lambda update-function-configuration
		--function-name s3-presign-lambda-dev 
		--memory-size 256 
		--timeout 30 
		--environment "Variables={S3_BUCKET=your-s3-bucket-name,VCPU_MEMORY_RATIO=1769,MAX_CONCURRENCY=50,AWS_EC2_METADATA_DISABLED=true}"

	aws lambda update-function-code
		--function-name s3-presign-lambda-prod
		--zip-file fileb://s3-presign-lambda-arm.zip
		--publish

	aws lambda update-function-configuration
		--function-name s3-presign-lambda-prod 
		--memory-size 256 
		--timeout 30 
		--environment "Variables={S3_BUCKET=your-s3-bucket-name,VCPU_MEMORY_RATIO=1769,MAX_CONCURRENCY=50,AWS_EC2_METADATA_DISABLED=true}"
	```

6. **Test**:

```bash
curl -X POST your-lambda-url/ \
	-H "Content-Type: application/json" \
	-H "X-User-Id: 1" \
	-d '{"filenames":["file1.jpg","file2.jpg","file3.jpg","file4.jpg","file5.jpg","file6.jpg","file7.jpg","file8.jpg","file9.jpg","file10.jpg","file11.jpg","file12.jpg","file13.jpg","file14.jpg","file15.jpg","file16.jpg","file17.jpg","file18.jpg","file19.jpg","file20.jpg","file21.jpg","file22.jpg","file23.jpg","file24.jpg","file25.jpg","file26.jpg","file27.jpg","file28.jpg","file29.jpg","file30.jpg","file31.jpg","file32.jpg","file33.jpg","file34.jpg","file35.jpg","file36.jpg","file37.jpg","file38.jpg","file39.jpg","file40.jpg","file41.jpg","file42.jpg","file43.jpg","file44.jpg","file45.jpg","file46.jpg","file47.jpg","file48.jpg","file49.jpg","file50.jpg","file51.jpg","file52.jpg","file53.jpg","file54.jpg","file55.jpg","file56.jpg","file57.jpg","file58.jpg","file59.jpg","file60.jpg","file61.jpg","file62.jpg","file63.jpg","file64.jpg","file65.jpg","file66.jpg","file67.jpg","file68.jpg","file69.jpg","file70.jpg","file71.jpg","file72.jpg","file73.jpg","file74.jpg","file75.jpg","file76.jpg","file77.jpg","file78.jpg","file79.jpg","file80.jpg","file81.jpg","file82.jpg","file83.jpg","file84.jpg","file85.jpg","file86.jpg","file87.jpg","file88.jpg","file89.jpg","file90.jpg","file91.jpg","file92.jpg","file93.jpg","file94.jpg","file95.jpg","file96.jpg","file97.jpg","file98.jpg","file99.jpg","file100.jpg","file101.jpg","file102.jpg","file103.jpg","file104.jpg","file105.jpg","file106.jpg","file107.jpg","file108.jpg","file109.jpg","file110.jpg","file111.jpg","file112.jpg","file113.jpg","file114.jpg","file115.jpg","file116.jpg","file117.jpg","file118.jpg","file119.jpg","file120.jpg","file121.jpg","file122.jpg","file123.jpg","file124.jpg","file125.jpg","file126.jpg","file127.jpg","file128.jpg","file129.jpg","file130.jpg","file131.jpg","file132.jpg","file133.jpg","file134.jpg","file135.jpg","file136.jpg","file137.jpg","file138.jpg","file139.jpg","file140.jpg","file141.jpg","file142.jpg","file143.jpg","file144.jpg","file145.jpg","file146.jpg","file147.jpg","file148.jpg","file149.jpg","file150.jpg","file151.jpg","file152.jpg","file153.jpg","file154.jpg","file155.jpg","file156.jpg","file157.jpg","file158.jpg","file159.jpg","file160.jpg","file161.jpg","file162.jpg","file163.jpg","file164.jpg","file165.jpg","file166.jpg","file167.jpg","file168.jpg","file169.jpg","file170.jpg","file171.jpg","file172.jpg","file173.jpg","file174.jpg","file175.jpg","file176.jpg","file177.jpg","file178.jpg","file179.jpg","file180.jpg","file181.jpg","file182.jpg","file183.jpg","file184.jpg","file185.jpg","file186.jpg","file187.jpg","file188.jpg","file189.jpg","file190.jpg","file191.jpg","file192.jpg","file193.jpg","file194.jpg","file195.jpg","file196.jpg","file197.jpg","file198.jpg","file199.jpg","file200.jpg"]}'
```

### Clean build

```bash
# Remove artifacts
rm -f bootstrap s3-presign-lambda s3-presign-lambda-arm.zip

# Clean Go caches
go clean -cache -modcache -testcache -i -x

# Optional: remove vendored deps and module files
rm -rf vendo
rm -f go.mod go.sum

# Re-init module
go mod init s3-presign-lambda; 
go mod tidy
```
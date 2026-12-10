//go:build api || local_integration

package e2e_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/rogpeppe/go-internal/testscript"
)

// cmdSOSMultipart implements a testscript custom command that handles
// multipart uploads, which no exo command can leave incomplete or list:
//
//	sos-multipart create BUCKET KEY
//	sos-multipart list BUCKET
//
// create starts a multipart upload of KEY, stores one part and leaves the
// upload incomplete. list writes the key of each incomplete upload of BUCKET
// to stdout, one per line, for the stdout command to check. The bucket must
// be in the zone of the run ($TEST_ZONE).
func cmdSOSMultipart(ts *testscript.TestScript, neg bool, args []string) {
	if neg {
		ts.Fatalf("unsupported: ! sos-multipart")
	}
	if len(args) < 2 {
		ts.Fatalf("usage: sos-multipart create BUCKET KEY | sos-multipart list BUCKET")
	}

	zone := ts.Getenv("TEST_ZONE")
	client := s3.New(s3.Options{
		Region:       zone,
		BaseEndpoint: aws.String(fmt.Sprintf("https://sos-%s.exo.io", zone)),
		UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(
			ts.Getenv("EXOSCALE_API_KEY"),
			ts.Getenv("EXOSCALE_API_SECRET"),
			"",
		),
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	switch op, bucket := args[0], args[1]; op {
	case "create":
		if len(args) != 3 {
			ts.Fatalf("usage: sos-multipart create BUCKET KEY")
		}
		key := args[2]

		created, err := client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		})
		if err != nil {
			ts.Fatalf("sos-multipart create: %v", err)
		}

		if _, err := client.UploadPart(ctx, &s3.UploadPartInput{
			Bucket:     aws.String(bucket),
			Key:        aws.String(key),
			UploadId:   created.UploadId,
			PartNumber: aws.Int32(1),
			Body:       bytes.NewReader([]byte("incomplete multipart upload part")),
		}); err != nil {
			ts.Fatalf("sos-multipart create: uploading part: %v", err)
		}

	case "list":
		if len(args) != 2 {
			ts.Fatalf("usage: sos-multipart list BUCKET")
		}

		var keys []string
		pages := s3.NewListMultipartUploadsPaginator(client, &s3.ListMultipartUploadsInput{
			Bucket: aws.String(bucket),
		})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			if err != nil {
				ts.Fatalf("sos-multipart list: %v", err)
			}
			for _, upload := range page.Uploads {
				keys = append(keys, aws.ToString(upload.Key)+"\n")
			}
		}
		if _, err := fmt.Fprint(ts.Stdout(), strings.Join(keys, "")); err != nil {
			ts.Fatalf("sos-multipart list: %v", err)
		}

	default:
		ts.Fatalf("sos-multipart: unknown operation %q, want create or list", op)
	}
}

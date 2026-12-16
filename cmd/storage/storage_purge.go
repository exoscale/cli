package storage

import (
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/spf13/cobra"

	exocmd "github.com/exoscale/cli/cmd"
	"github.com/exoscale/cli/pkg/clicmd"
	"github.com/exoscale/cli/pkg/globalstate"
	"github.com/exoscale/cli/pkg/storage/sos"
	"github.com/exoscale/cli/utils"
)

type storagePurgeCmd struct {
	clicmd.CliCommandSettings `cli-cmd:"-"`

	_ bool `cli-cmd:"purge"`

	Target string `cli-arg:"#" cli-usage:"sos://BUCKET/[OBJECT|PREFIX/]"`

	Force   bool `cli-short:"f" cli-usage:"attempt to perform the operation without prompting for confirmation"`
	Verbose bool `cli-short:"v" cli-usage:"output deleted objects and aborted multipart uploads"`
}

func (c *storagePurgeCmd) CmdAliases() []string { return nil }
func (c *storagePurgeCmd) CmdShort() string {
	return "Purge objects, their versions and incomplete multipart uploads"
}
func (c *storagePurgeCmd) CmdLong() string {
	return `This command purges objects and object versions stored in a bucket,
and aborts the incomplete multipart uploads, deleting their uploaded parts.

A path ending with "/" purges everything under it, any other path purges the
object with that exact key only:

    exo storage purge sos://my-bucket/
    exo storage purge sos://my-bucket/some-prefix/
    exo storage purge sos://my-bucket/some-prefix/some-object
`
}

func (c *storagePurgeCmd) CmdPreRun(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		clicmd.CmdExitOnUsageError(cmd, "invalid arguments")
	}

	if err := clicmd.CliCommandDefaultPreRun(c, cmd, args); err != nil {
		return err
	}

	if _, _, err := parsePath(c.Target); err != nil {
		clicmd.CmdExitOnUsageError(cmd, err.Error())
	}

	return nil
}

func (c *storagePurgeCmd) CmdRun(_ *cobra.Command, _ []string) error {
	bucket, prefix, err := parsePath(c.Target)
	if err != nil {
		return err
	}
	// The target as an sos:// URL, even when given as a bare bucket name.
	target := sos.BucketPrefix + bucket + "/" + prefix
	// A path that doesn't end with "/" targets a single object.
	isObject := prefix != "" && !strings.HasSuffix(prefix, "/")

	if !c.Force {
		if !utils.AskQuestion(exocmd.GContext, fmt.Sprintf("Are you sure you want to delete %s?", target)) {
			return nil
		}
	}

	storage, err := sos.NewStorageClient(
		exocmd.GContext,
		sos.ClientOptZoneFromBucket(exocmd.GContext, bucket),
	)
	if err != nil {
		return fmt.Errorf("unable to initialize storage client: %w", err)
	}

	// Each error is printed as it comes, the purge goes on with the rest and
	// fails at the end.
	var failures, deleted int

	deletedChan, errChan := storage.DeleteObjectVersions(exocmd.GContext, bucket, prefix)

	for deletedChan != nil || errChan != nil {
		select {
		case err, ok := <-errChan:
			if !ok {
				errChan = nil
				continue
			}
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			failures++
		case deletedElt, ok := <-deletedChan:
			if !ok {
				deletedChan = nil
				continue
			}
			deleted++
			if c.Verbose {
				line := "deleted: " + aws.ToString(deletedElt.Key)
				if version := aws.ToString(deletedElt.VersionId); version != "" {
					line += " (version " + version + ")"
				}
				fmt.Println(line)
			}
		}
	}

	// Printed as they go: aborting thousands of uploads takes minutes.
	var aborted int
	errs := storage.AbortMultipartUploads(exocmd.GContext, bucket, prefix, func(upload types.MultipartUpload) {
		aborted++
		if c.Verbose {
			fmt.Println("aborted multipart upload:", aws.ToString(upload.Key))
		}
	})
	for _, err := range errs {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		failures++
	}

	if failures > 0 {
		return fmt.Errorf("purge incomplete: %d error(s)", failures)
	}

	// Nothing matched: not an error, but likely a mistyped path, e.g. a folder
	// given without its trailing slash, which targets a single object.
	if deleted == 0 && aborted == 0 {
		if isObject {
			fmt.Fprintf(os.Stderr,
				"warning: no object or incomplete multipart upload with the key %q, nothing purged; to purge a folder, end the path with \"/\": %s/\n",
				prefix, target)
		} else {
			fmt.Fprintf(os.Stderr, "warning: nothing to purge under %s\n", target)
		}
	}

	if !globalstate.Quiet {
		fmt.Println("Purge completed")
	}
	return nil
}

func init() {
	cobra.CheckErr(clicmd.RegisterCLICommand(Cmd, &storagePurgeCmd{
		CliCommandSettings: clicmd.DefaultCLICmdSettings(),
	}))
}

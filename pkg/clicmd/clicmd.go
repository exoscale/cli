package clicmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/go-multierror"
	"github.com/iancoleman/strcase"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/exoscale/cli/pkg/account"
	"github.com/exoscale/cli/pkg/output"
	"github.com/exoscale/cli/table"
	"github.com/exoscale/cli/utils"
)

// cliCommandImplemError represents an implementation error for a cliCommand.
type cliCommandImplemError struct {
	reason string
}

// Error returns a string representation of the cliCommandImplemError.
func (e cliCommandImplemError) Error() string {
	return fmt.Sprintf(
		"CLI command implementation error: %s. "+
			"This is a bug, and should be reported to the maintainers of this tool.",
		e.reason)
}

const CmdFlagForceHelp = "attempt to perform the operation without prompting for confirmation"

// CmdCheckRequiredFlags evaluates the specified flags as parsed in the cobra.Command flagset to check that
// their value is unset (i.e. null/empty/zero, depending on the type), and returns a multierror listing all
// flags missing a required value.
func CmdCheckRequiredFlags(cmd *cobra.Command, flags []string) error {
	var err *multierror.Error

	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		for _, fn := range flags {
			if flag.Name == fn {
				var hasValue bool

				switch flag.Value.Type() {
				case "string":
					if flag.Value.String() != "" {
						hasValue = true
					}

				// Slice flags print as "[]" when empty, so check their
				// length rather than their string value.
				case "stringSlice", "stringArray":
					hasValue = len(flag.Value.(pflag.SliceValue).GetSlice()) > 0

				case "int", "uint", "int8", "uint8", "int16", "uint16", "int32", "uint32", "int64", "uint64",
					"float32", "float64":
					if flag.Value.String() != "0" {
						hasValue = true
					}
				}

				if !hasValue {
					err = multierror.Append(err, fmt.Errorf("no value specified for flag %q", fn))
				}
			}
		}
	})

	return err.ErrorOrNil()
}

// CmdSetZoneFlagFromDefault attempts to set the "--zone" flag value based on the current active account's
// default zone setting if set. This is a convenience helper, there is no guarantee that the flag will be
// set once this function returns.
func CmdSetZoneFlagFromDefault(cmd *cobra.Command) {
	if cmd.Flag("zone").Value.String() == "" {
		cmd.Flag("zone").Value.Set(account.CurrentAccount.DefaultZone) // nolint:errcheck
	}
}

// CmdSetTemplateFlagFromDefault  attempts to set the "--template" flag value based on the current active account's
// default template setting if set. This is a convenience helper, there is no guarantee that the flag will be
// set once this function returns.
func CmdSetTemplateFlagFromDefault(cmd *cobra.Command) {
	if cmd.Flag("template").Value.String() == "" {
		if account.CurrentAccount.DefaultTemplate != "" {
			cmd.Flag("template").Value.Set(account.CurrentAccount.DefaultTemplate) // nolint:errcheck
		} else {
			cmd.Flag("template").Value.Set(DefaultTemplate) // nolint:errcheck
		}
	}
}

func CmdExitOnUsageError(cmd *cobra.Command, reason string) {
	cmd.PrintErrln(fmt.Sprintf("error: %s", reason))
	cmd.Usage() // nolint:errcheck
	os.Exit(1)
}

// CmdShowHelpFlags outputs flags matching the specified prefix in the provided flag set.
// This can be used for example to craft specialized usage help messages for hidden flags.
func CmdShowHelpFlags(flags *pflag.FlagSet, prefix string) {
	buf := bytes.NewBuffer(nil)
	t := table.NewEmbeddedTable(buf)

	flags.VisitAll(func(flag *pflag.Flag) {
		if strings.HasPrefix(flag.Name, prefix) {
			t.Append([]string{"--" + flag.Name, flag.Usage})
		}
	})

	t.Render()
	fmt.Print(buf)
}

// CliCommandSettings represents a CLI command settings.
type CliCommandSettings struct {
	OutputFunc func(o output.Outputter, err error) error
}

// DefaultCLICmdSettings returns a cliCommandSettings struct initialized
// with default values.
func DefaultCLICmdSettings() CliCommandSettings {
	return CliCommandSettings{
		OutputFunc: utils.PrintOutput,
	}
}

// cliCommand is the interface to implement for leveraging the automatic CLI
// command generation system based on implementer struct tags.
//
// For reference, implementers can look up the unit tests (testCLICmd struct).
// By default, all struct fields are parsed for tags: if you have private
// fields used for internal purpose, set the tag `cli:"-"` on those to exclude
// them from the CLI command evaluation process.
//
// Note: this system is an attempt at reducing the amount of boilerplate code
// required to implement CLI commands, and pagmatically supports only the
// most common CLI flag types used across the codebase (e.g. for simple CRUD
// commands). It is not one-size-fits-all and doesn't strive to be: if as a
// CLI command implementer you hit a limitation in a use case more complex
// than usual, you always have the option to use vanilla cobra/pflags, which
// is certainly easier than try to implement the missing functionnality in
// this "framework".
type cliCommand interface {
	CmdAliases() []string
	CmdShort() string
	CmdLong() string
	CmdPreRun(*cobra.Command, []string) error
	CmdRun(*cobra.Command, []string) error
}

// cliCommandFlagName returns the CLI flag name corresponding to the field
// specified from the cliCommand.
func cliCommandFlagName(c cliCommand, field interface{}) (string, error) {
	fieldValue := reflect.ValueOf(field)
	if fieldValue.Kind() != reflect.Pointer || fieldValue.IsNil() {
		return "", fmt.Errorf("field must be a non-nil pointer value")
	}

	cv := reflect.ValueOf(c).Elem()
	for i := 0; i < cv.NumField(); i++ {
		structField := cv.Type().Field(i)

		if cv.Field(i).UnsafeAddr() == fieldValue.Pointer() {
			flagName := strcase.ToKebab(structField.Name)
			if v, ok := structField.Tag.Lookup("cli-flag"); ok {
				flagName = v
			}

			return flagName, nil
		}
	}

	return "", fmt.Errorf("field not found in struct %s", cv.Type())
}

func ConvertIfSpecialEmptyMap(m map[string]string) map[string]string {
	// since it is not possible to pass an empty map
	// with a spf13/pflag https://github.com/spf13/pflag/issues/312
	// we use the special value of a map with only
	// one empty string key and the empty string value
	// as the "empty map"
	// this allows users to clear the labels of
	// a resource by passing "--label=[=]"
	v, ok := m[""]
	if ok && v == "" {
		return map[string]string{}
	}

	return m
}

func MustCLICommandFlagName(c cliCommand, field interface{}) string {
	v, err := cliCommandFlagName(c, field)
	if err != nil {
		panic(cliCommandImplemError{fmt.Sprintf("cliCommandFlagName: %s", err)})
	}

	return v
}

var (
	durationType = reflect.TypeFor[time.Duration]()
	timeType     = reflect.TypeFor[time.Time]()
)

// isPflagValue returns true if a pointer to the specified type implements
// the pflag.Value interface.
func isPflagValue(t reflect.Type) bool {
	return reflect.PointerTo(t).Implements(reflect.TypeFor[pflag.Value]())
}

// cliCommandArgLabel returns the label of the positional argument
// corresponding to the specified struct field.
func cliCommandArgLabel(f reflect.StructField) string {
	if u, ok := f.Tag.Lookup("cli-usage"); ok {
		return u
	}

	return strings.ToUpper(strcase.ToKebab(f.Name))
}

// cliCommandFlagSet generates a pflag.FlagSet struct from the specified
// cliCommand struct tags. Supported tags are:
//   - cli-flag:"<flag name>": override the flag name derived by default from
//     the struct field name (e.g.: cliCommand.SomeArg -> "--some-arg").
//   - cli-short:"<character>": an optional short version of the flag, e.g.
//     Zone string `cli-short:"z"` generates the CLI flag "--zone, -z".
//   - cli-usage:"<usage help>": an optional string to use as flag usage
//     help message. For positional arguments, this field is used as argument
//     label for the "use" command help.
//   - cli-hidden:"": mark the corresponding flag "hidden"
//   - cli-deprecated:"<deprecation message>": mark the corresponding flag as hidden
//     and display the deprecation message when used.
//
// Fields of a type implementing pflag.Value (through a pointer receiver) are
// registered as generic flags, cf. BinaryValue. time.Duration fields are
// registered as duration flags (e.g. "--expires 15m"), and time.Time fields
// as RFC 3339 timestamps (e.g. "--since 2023-06-07T10:00:00+02:00").
func cliCommandFlagSet(c cliCommand) (*pflag.FlagSet, error) {
	fs := pflag.NewFlagSet("", pflag.ExitOnError)
	cv := reflect.ValueOf(c)

	if cv.Kind() == reflect.Pointer {
		cv = cv.Elem()
	}

	for i := 0; i < cv.NumField(); i++ {
		cTypeField := cv.Type().Field(i)

		if v, ok := cTypeField.Tag.Lookup("cli"); ok && v == "-" {
			continue
		}

		if _, ok := cTypeField.Tag.Lookup("cli-cmd"); ok {
			continue
		}

		if _, ok := cTypeField.Tag.Lookup("cli-arg"); ok {
			continue
		}

		flagName := strcase.ToKebab(cTypeField.Name)
		if v, ok := cTypeField.Tag.Lookup("cli-flag"); ok {
			flagName = v
		}

		flagShort := ""
		if v, ok := cTypeField.Tag.Lookup("cli-short"); ok {
			flagShort = v
		}

		flagUsage := ""
		if v, ok := cTypeField.Tag.Lookup("cli-usage"); ok {
			flagUsage = v
		}

		var deprecatedMsg *string
		if v, ok := cTypeField.Tag.Lookup("cli-deprecated"); ok {
			deprecatedMsg = &v
		}

		flagDefaultValue := cv.Field(i).Interface()

		switch t := cTypeField.Type.Kind(); {
		case cTypeField.Type == durationType:
			// durationType is checked before the reflect.Kind switches: the kind of
			// time.Duration is reflect.Int64, so it would otherwise be handled as a
			// plain int64 and reject values such as "15m".
			fs.DurationP(flagName, flagShort, flagDefaultValue.(time.Duration), flagUsage)

		case cTypeField.Type == timeType:
			// time.Time is a struct: it would otherwise be refused as unsupported.
			// The flag holds its own copy of the value, which is copied back to
			// the struct field by CliCommandDefaultPreRun().
			v := timeValue(flagDefaultValue.(time.Time))
			fs.VarP(&v, flagName, flagShort, flagUsage)

		case isPflagValue(cTypeField.Type):
			// The flag holds its own copy of the value, which is copied back
			// to the struct field by CliCommandDefaultPreRun().
			v := reflect.New(cTypeField.Type)
			v.Elem().Set(cv.Field(i))
			fs.VarP(v.Interface().(pflag.Value), flagName, flagShort, flagUsage)

		case t == reflect.String:
			fs.StringP(flagName, flagShort, fmt.Sprint(flagDefaultValue), flagUsage)

		case t == reflect.Int64:
			fs.Int64P(flagName, flagShort, flagDefaultValue.(int64), flagUsage)

		case t == reflect.Bool:
			fs.BoolP(flagName, flagShort, flagDefaultValue.(bool), flagUsage)

		case t == reflect.Slice:
			if cTypeField.Type.Elem().Kind() != reflect.String {
				return nil, cliCommandImplemError{
					fmt.Sprintf("unsupported type []%s for field %s.%s", t, cv.Type(), cTypeField.Name),
				}
			}

			fs.StringSliceP(flagName, flagShort, flagDefaultValue.([]string), flagUsage)

		case t == reflect.Map:
			if cTypeField.Type.Elem().Kind() != reflect.String {
				return nil, cliCommandImplemError{
					fmt.Sprintf(
						"unsupported type map[string]%s for field %s.%s",
						t,
						cv.Type(),
						cTypeField.Name,
					),
				}
			}

			fs.StringToStringP(flagName, flagShort, flagDefaultValue.(map[string]string), flagUsage)

		default:
			return nil, cliCommandImplemError{fmt.Sprintf("unsupported type %s", t)}
		}
		if deprecatedMsg != nil {
			if err := fs.MarkDeprecated(flagName, *deprecatedMsg); err != nil {
				return nil, cliCommandImplemError{
					reason: fmt.Sprintf("unable to deprecate flag: %s, err: %s", flagName, err.Error()),
				}
			}
		}

		if _, ok := cTypeField.Tag.Lookup("cli-hidden"); ok {
			if err := fs.MarkHidden(flagName); err != nil {
				return nil, cliCommandImplemError{
					reason: fmt.Sprintf("error marking flag %q hidden: %v", flagName, err),
				}
			}
		}
	}

	return fs, nil
}

// cliCommandUse generates the cobra.Command "Use" field and positional metadata
// from the specified cliCommand struct tags. Supported tags are:
//   - cli-cmd:"<command name>": the name of the command (required).
//   - cli-usage:"<usage help>": an optional string to use as argument label
//     for the "use" command help.
//   - cli-arg:"<p>": declare a command line positional argument. Depending
//     on the type of the structure field (string or []string), the value of
//     <p> can either be "#" to declare a single argument which position
//     matches the one of the corresponding *ARGUMENT field* in the struct
//     type definition, or "?" to declare an optional single argument. If the
//     struct field is a []string, the result is a variadic (i.e. 0 or more)
//     list of remaining arguments; if "cli-arg:"?"` is specified, the list
//     will be marked as optional in the "use" command help. A []string
//     argument can be followed by required ("#") single arguments, which take
//     the last command line arguments (e.g. "FILE... DESTINATION"); an
//     optional argument or another list can't follow it.
func cliCommandUse(c cliCommand) (string, []PositionalArgument, error) {
	var (
		commandName string
		use         = make([]string, 0)
		arguments   = make([]PositionalArgument, 0)
		afterList   bool
	)

	cv := reflect.ValueOf(c)

	if cv.Kind() == reflect.Pointer {
		cv = cv.Elem()
	}

	for i := 0; i < cv.NumField(); i++ {
		cTypeField := cv.Type().Field(i)

		if v, ok := cv.Type().Field(i).Tag.Lookup("cli-cmd"); ok {
			commandName = v
			continue
		}

		if v, ok := cTypeField.Tag.Lookup("cli-arg"); ok {
			argLabel := cliCommandArgLabel(cTypeField)
			argument := PositionalArgument{Label: argLabel, Required: v == "#"}

			// After a list, the arguments are split from the end: only required
			// single arguments are unambiguous there.
			if afterList && (v == "?" || cTypeField.Type.Kind() == reflect.Slice) {
				return "", nil, cliCommandImplemError{fmt.Sprintf(
					"field %s.%s: only required single arguments can follow a list argument",
					cv.Type(),
					cTypeField.Name,
				)}
			}

			switch t := cTypeField.Type.Kind(); {
			case cTypeField.Type == timeType, isPflagValue(cTypeField.Type), t == reflect.Int64, t == reflect.String:
				if v == "?" {
					use = append(use, "["+argLabel+"]")
				} else {
					use = append(use, argLabel)
				}

			case t == reflect.Slice:
				if cTypeField.Type.Elem().Kind() != reflect.String {
					return "", nil, cliCommandImplemError{fmt.Sprintf(
						"unsupported type []%s for field %s.%s",
						cTypeField.Type.Elem().Kind(),
						cv.Type(),
						cTypeField.Name,
					)}
				}

				if v == "?" {
					use = append(use, "["+argLabel+"]...")
				} else {
					use = append(use, argLabel+"...")
				}
				afterList = true
				argument.Variadic = true

			default:
				return "", nil, cliCommandImplemError{fmt.Sprintf(
					"unsupported type %s on field %s.%s",
					cTypeField.Type.Kind(),
					cv.Type(),
					cTypeField.Name,
				)}
			}
			arguments = append(arguments, argument)
		}
	}

	if commandName == "" {
		return "", nil, cliCommandImplemError{
			fmt.Sprintf("`cli-cmd` tag missing from struct %s", cv.Type()),
		}
	}

	use = append([]string{commandName}, use...)

	return strings.Join(use, " "), arguments, nil
}

// CliCommandDefaultPreRun is a convenience helper function that can be used
// in cliCommand.cmdPreRun() hooks to automagically retrieve values for the
// struct flags/args fields from a cobra.Command and args provided, and set
// corresponding fields on the struct implementing the cliCommand interface.
func CliCommandDefaultPreRun(c cliCommand, cmd *cobra.Command, args []string) error { //nolint:gocyclo
	cv := reflect.ValueOf(c)

	if cv.Kind() == reflect.Pointer {
		cv = cv.Elem()
	}

	argp := 0
	for i := 0; i < cv.NumField(); i++ {
		cField := cv.Field(i)
		cTypeField := cv.Type().Field(i)

		if v, ok := cTypeField.Tag.Lookup("cli"); ok && v == "-" {
			continue
		}

		if _, ok := cTypeField.Tag.Lookup("cli-cmd"); ok {
			continue
		}

		// Positional args handling:
		if argMode, ok := cTypeField.Tag.Lookup("cli-arg"); ok {
			switch t := cTypeField.Type.Kind(); {
			case cTypeField.Type == durationType:
				// durationType is checked before the reflect.Kind switches: the kind of
				// time.Duration is reflect.Int64, so it would otherwise be handled as a
				// plain int64 and reject values such as "15m".
				if argp >= len(args) {
					if argMode == "#" {
						return fmt.Errorf("missing arguments, run with --help for usage")
					}
					break
				}

				argVal, err := time.ParseDuration(args[argp])
				if err != nil {
					return fmt.Errorf("invalid value for %s: %w", cliCommandArgLabel(cTypeField), err)
				}
				cField.Set(reflect.ValueOf(argVal))

			case cTypeField.Type == timeType:
				if argp >= len(args) {
					if argMode == "#" {
						return fmt.Errorf("missing arguments, run with --help for usage")
					}
					break
				}

				var argVal timeValue
				if err := argVal.Set(args[argp]); err != nil {
					return fmt.Errorf("invalid value for %s: %w", cliCommandArgLabel(cTypeField), err)
				}
				cField.Set(reflect.ValueOf(time.Time(argVal)))

			case isPflagValue(cTypeField.Type):
				if argp >= len(args) {
					if argMode == "#" {
						return fmt.Errorf("missing arguments, run with --help for usage")
					}
					break
				}

				if err := cField.Addr().Interface().(pflag.Value).Set(args[argp]); err != nil {
					return fmt.Errorf("invalid value for %s: %w", cliCommandArgLabel(cTypeField), err)
				}

			case t == reflect.Int64:
				switch argMode {
				case "#":
					// Required arg
					if argp >= len(args) {
						return fmt.Errorf("missing arguments, run with --help for usage")
					}

					argVal, err := strconv.Atoi(args[argp])
					if err != nil {
						return fmt.Errorf("invalid value %q", args[argp])
					}
					cField.SetInt(int64(argVal))
				case "?":
					// Optional arg
					if argp < len(args) {
						argVal, err := strconv.Atoi(args[argp])
						if err != nil {
							return fmt.Errorf("invalid value %q", args[argp])
						}
						cField.SetInt(int64(argVal))
					}
				}

			case t == reflect.String:
				switch argMode {
				case "#":
					// Required arg
					if argp >= len(args) {
						return fmt.Errorf("missing arguments, run with --help for usage")
					}
					cField.SetString(args[argp])
				case "?":
					// Optional arg
					if argp < len(args) {
						cField.SetString(args[argp])
					}
				}

			case t == reflect.Slice:
				if cTypeField.Type.Elem().Kind() != reflect.String {
					return cliCommandImplemError{fmt.Sprintf(
						"unsupported type []%s for field %s.%s",
						cTypeField.Type.Elem().Kind(),
						cv.Type(),
						cTypeField.Name,
					)}
				}

				// Leave one argument to each argument declared after the list
				// (only required single ones are allowed there, cf.
				// cliCommandUse): "FILE... DESTINATION" gives the last
				// argument to DESTINATION.
				end := len(args)
				for j := i + 1; j < cv.NumField(); j++ {
					if _, ok := cv.Type().Field(j).Tag.Lookup("cli-arg"); ok {
						end--
					}
				}

				if argp < end {
					cField.Set(reflect.ValueOf(args[argp:end]))
				}

				// The arguments declared after the list start where it stops.
				argp = max(argp, end)
				continue

			default:
				return cliCommandImplemError{fmt.Sprintf(
					"unsupported type %s on field %s.%s", t, cv.Type(), cTypeField.Name,
				)}
			}

			argp++
			continue
		}

		// Optional flags handling:
		flagName := strcase.ToKebab(cv.Type().Field(i).Name)
		if v, ok := cTypeField.Tag.Lookup("cli-flag"); ok {
			flagName = v
		}

		if cmd.Flags().Lookup(flagName) == nil {
			return cliCommandImplemError{fmt.Sprintf(
				"flag --%s not declared for field %s.%s",
				flagName,
				cv.Type(),
				cv.Type().Field(i).Name,
			)}
		}

		switch t := cTypeField.Type.Kind(); {
		case cTypeField.Type == durationType:
			// durationType is checked before the reflect.Kind switches: the kind of
			// time.Duration is reflect.Int64, so it would otherwise be handled as a
			// plain int64 and reject values such as "15m".
			v, err := cmd.Flags().GetDuration(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag --%s: %s", flagName, err)
			}
			cField.Set(reflect.ValueOf(v))

		case cTypeField.Type == timeType:
			// The value has already been parsed by pflag, copy it to the struct field.
			v, ok := cmd.Flags().Lookup(flagName).Value.(*timeValue)
			if !ok {
				return cliCommandImplemError{fmt.Sprintf(
					"flag --%s has type %T, expected *clicmd.timeValue for field %s.%s",
					flagName,
					cmd.Flags().Lookup(flagName).Value,
					cv.Type(),
					cTypeField.Name,
				)}
			}
			cField.Set(reflect.ValueOf(time.Time(*v)))

		case isPflagValue(cTypeField.Type):
			// The value has already been parsed by pflag, copy it to the struct field.
			fv := reflect.ValueOf(cmd.Flags().Lookup(flagName).Value)
			if fv.Type() != reflect.PointerTo(cTypeField.Type) {
				return cliCommandImplemError{fmt.Sprintf(
					"flag --%s has type %s, expected %s for field %s.%s",
					flagName,
					fv.Type(),
					reflect.PointerTo(cTypeField.Type),
					cv.Type(),
					cTypeField.Name,
				)}
			}
			cField.Set(fv.Elem())

		case t == reflect.String:
			v, err := cmd.Flags().GetString(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag --%s: %s", flagName, err)
			}
			cField.SetString(v)

		case t == reflect.Int64:
			v, err := cmd.Flags().GetInt64(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag --%s: %s", flagName, err)
			}
			cField.SetInt(v)

		case t == reflect.Bool:
			v, err := cmd.Flags().GetBool(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag %s: --%s", flagName, err)
			}
			cField.SetBool(v)

		case t == reflect.Slice:
			if cv.Type().Field(i).Type.Elem().Kind() != reflect.String {
				return cliCommandImplemError{
					fmt.Sprintf(
						"unsupported type []%s for field %s.%s",
						cv.Type().Field(i).Type.Elem().Kind(),
						cv.Type(),
						cv.Type().Field(i).Name),
				}
			}

			v, err := cmd.Flags().GetStringSlice(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag %s: %s", flagName, err)
			}
			cField.Set(reflect.ValueOf(v))

		case t == reflect.Map:
			if cv.Type().Field(i).Type.Elem().Kind() != reflect.String {
				return cliCommandImplemError{
					fmt.Sprintf(
						"unsupported type map[string]%s for field %s.%s",
						cv.Type().Field(i).Type.Elem().Kind(),
						cv.Type(),
						cv.Type().Field(i).Name),
				}
			}

			v, err := cmd.Flags().GetStringToString(flagName)
			if err != nil {
				return fmt.Errorf("error retrieving value for flag %s: %s", flagName, err)
			}
			cField.Set(reflect.ValueOf(v))

		default:
			return cliCommandImplemError{fmt.Sprintf("unsupported type %s", t)}
		}
	}

	return nil
}

// RegisterCLICommand registers the specified cliCommand instance to the
// current CLI framework (currently Cobra).
func RegisterCLICommand(parent *cobra.Command, c cliCommand) error {
	cmdUse, arguments, err := cliCommandUse(c)
	if err != nil {
		return fmt.Errorf("error initializing CLI command: %s", err)
	}
	encoded, err := json.Marshal(arguments)
	if err != nil {
		return fmt.Errorf("error initializing CLI command: %s", err)
	}

	cmd := &cobra.Command{
		Use:     cmdUse,
		Aliases: c.CmdAliases(),
		Short:   c.CmdShort(),
		Long:    c.CmdLong(),
		PreRunE: c.CmdPreRun,
		RunE:    c.CmdRun,
		Annotations: map[string]string{
			positionalArgumentsAnnotation: string(encoded),
		},
	}

	cmdFlags, err := cliCommandFlagSet(c)
	if err != nil {
		return fmt.Errorf("error initializing CLI command: %s", err)
	}
	if cmdFlags != nil {
		cmdFlags.VisitAll(func(flag *pflag.Flag) {
			cmd.Flags().AddFlag(flag)
		})
	}

	if d, ok := c.(cliCommandDeprecated); ok && d.CmdDeprecated() != "" {
		Deprecate(cmd, d.CmdDeprecated())
	}

	parent.AddCommand(cmd)

	return nil
}

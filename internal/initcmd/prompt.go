package initcmd

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// PromptOptions interactively prompts on in/out for any field not listed in skip.
// Pressing Enter on an empty line accepts the corresponding default value.
func PromptOptions(in io.Reader, out io.Writer, defaults Options, skip map[string]bool) (Options, error) {
	opts := defaults
	reader := bufio.NewReader(in)

	readLine := func(prompt string) (string, error) {
		if _, err := fmt.Fprint(out, prompt); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		trimmed := strings.TrimSpace(line)
		if err == io.EOF && line == "" {
			return "", io.EOF
		}
		return trimmed, nil
	}

	if !skip["name"] {
		val, err := readLine(fmt.Sprintf("Addon name [%s]: ", opts.Name))
		if err != nil {
			return opts, err
		}
		if val != "" {
			opts.Name = val
		}
	}

	if !skip["description"] {
		val, err := readLine(fmt.Sprintf("Description [%s]: ", opts.Description))
		if err != nil {
			return opts, err
		}
		if val != "" {
			opts.Description = val
		}
	}

	if !skip["lang"] {
		for {
			val, err := readLine(fmt.Sprintf("Script language (ts/js) [%s]: ", opts.Lang))
			if err != nil {
				return opts, err
			}
			if val == "" {
				break
			}
			lower := strings.ToLower(val)
			if lower == "ts" || lower == "js" {
				opts.Lang = lower
				break
			}
			if _, wErr := fmt.Fprintf(out, "Invalid language %q. Please enter \"ts\" or \"js\".\n", val); wErr != nil {
				return opts, wErr
			}
		}
	}

	if !skip["pack"] {
		for {
			val, err := readLine(fmt.Sprintf("Pack type (all/behavior/resource) [%s]: ", opts.Pack))
			if err != nil {
				return opts, err
			}
			if val == "" {
				break
			}
			lower := strings.ToLower(val)
			if lower == "all" || lower == "behavior" || lower == "resource" {
				opts.Pack = lower
				break
			}
			if _, wErr := fmt.Fprintf(out, "Invalid pack type %q. Please enter \"all\", \"behavior\", or \"resource\".\n", val); wErr != nil {
				return opts, wErr
			}
		}
	}

	if !skip["git"] {
		defaultPrompt := "Y/n"
		if !opts.GitInit {
			defaultPrompt = "y/N"
		}
		for {
			val, err := readLine(fmt.Sprintf("Initialize git repository (%s): ", defaultPrompt))
			if err != nil {
				return opts, err
			}
			if val == "" {
				break
			}
			switch strings.ToLower(val) {
			case "y", "yes":
				opts.GitInit = true
				return opts, nil
			case "n", "no":
				opts.GitInit = false
				return opts, nil
			default:
				if _, wErr := fmt.Fprintf(out, "Invalid answer %q. Please enter \"y\" or \"n\".\n", val); wErr != nil {
					return opts, wErr
				}
			}
		}
	}

	return opts, nil
}

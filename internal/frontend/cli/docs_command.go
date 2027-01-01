package cli

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"strings"

	productcontent "reasonix/docs"
	"reasonix/internal/base/i18n"
)

// cliHelpSection is one titled slice of the bundled CLI help: a "##" chapter
// (its "###" subsections included) or a "###" subsection on its own.
type cliHelpSection struct {
	level int
	title string
	body  string
}

// docsCommand prints the CLI help bundled in this build for the person running
// the CLI: the topic list, one topic's section, or the sections matching a
// keyword. The /docs slash command and the docs tool remain the model's own
// retrieval path.
func docsCommand(args []string) int {
	flags := flag.NewFlagSet("docs", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	lang := flags.String("lang", "zh", "help language: zh or en")
	all := flags.Bool("all", false, "print the whole CLI help")
	flags.Usage = func() {
		_, _ = os.Stderr.WriteString(`Usage:
  reasonix docs [--lang zh|en]                  list the CLI help topics
  reasonix docs <topic> [--lang zh|en]          print one topic, or search by keyword
  reasonix docs --all [--lang zh|en]            print the whole CLI help
`)
	}
	flagArgs, topicArgs := splitDocsArgs(args)
	if code, ok := parseCommandFlags(flags, flagArgs); !ok {
		return code
	}
	doc, display, ok := cliHelpDocument(*lang)
	if !ok {
		fmt.Fprintln(os.Stderr, i18n.M.ErrorPrefix, "docs: unsupported --lang (use zh or en)")
		return 2
	}
	topic := strings.TrimSpace(strings.Join(topicArgs, " "))
	switch {
	case *all:
		fmt.Print(doc)
	case topic == "":
		printCLIHelpIndex(doc, display)
	default:
		printCLIHelpTopic(doc, topic, display)
	}
	return 0
}

// splitDocsArgs lets the topic come before or after the flags: the standard
// flag parser stops at the first non-flag argument.
func splitDocsArgs(args []string) (flagArgs, topicArgs []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			return flagArgs, append(topicArgs, args[i+1:]...)
		case arg == "--lang" || arg == "-lang":
			flagArgs = append(flagArgs, arg)
			if i+1 < len(args) {
				i++
				flagArgs = append(flagArgs, args[i])
			}
		case strings.HasPrefix(arg, "--lang=") || strings.HasPrefix(arg, "-lang=") ||
			arg == "--all" || arg == "-all" || arg == "--help" || arg == "-h":
			flagArgs = append(flagArgs, arg)
		default:
			topicArgs = append(topicArgs, arg)
		}
	}
	return flagArgs, topicArgs
}

// cliHelpDocument returns the bundled CLI help in the requested language.
func cliHelpDocument(lang string) (doc, display string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "en", "en-us", "en-gb":
		b, err := fs.ReadFile(productcontent.Content, "CLI.md")
		return string(b), "en", err == nil
	case "", "zh", "zh-cn":
		b, err := fs.ReadFile(productcontent.Content, "CLI.zh-CN.md")
		return string(b), "zh", err == nil
	}
	return "", "", false
}

// cliHelpSections splits the help into its "##" chapters and "###" subsections.
// A chapter's body includes its subsections; each subsection is also listed on
// its own so a "###" heading can be looked up directly.
func cliHelpSections(doc string) []cliHelpSection {
	lines := strings.Split(doc, "\n")
	var out []cliHelpSection
	for i := range lines {
		level, title := cliHelpHeading(lines[i])
		if level < 2 || level > 3 {
			continue
		}
		j := i + 1
		for j < len(lines) {
			if next, _ := cliHelpHeading(lines[j]); next >= 2 && next <= level {
				break
			}
			j++
		}
		out = append(out, cliHelpSection{
			level: level,
			title: title,
			body:  strings.TrimRight(strings.Join(lines[i:j], "\n"), "\n"),
		})
	}
	return out
}

func cliHelpHeading(line string) (int, string) {
	line = strings.TrimRight(line, "\r")
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n < 2 || n > 3 || n >= len(line) || line[n] != ' ' {
		return 0, ""
	}
	return n, strings.TrimSpace(line[n:])
}

func printCLIHelpIndex(doc, lang string) {
	if lang == "en" {
		fmt.Println("Reasonix CLI help (built in):")
	} else {
		fmt.Println("Reasonix CLI 使用帮助（内置）：")
	}
	fmt.Println()
	for line := range strings.SplitSeq(doc, "\n") {
		switch level, title := cliHelpHeading(line); level {
		case 2:
			fmt.Println("  " + title)
		case 3:
			fmt.Println("    " + title)
		}
	}
	fmt.Println()
	if lang == "en" {
		fmt.Println("reasonix docs <topic> prints one section; a keyword that is not a heading is searched; reasonix docs --all prints the whole help.")
	} else {
		fmt.Println("reasonix docs <主题> 查看一节；匹配不到标题时按关键词搜索；reasonix docs --all 打印全文。")
	}
}

func printCLIHelpTopic(doc, topic, lang string) {
	sections := cliHelpSections(doc)
	terms := strings.Fields(strings.ToLower(topic))
	if got := cliHelpByTitle(sections, terms, 2); len(got) > 0 {
		cliHelpPrint(got)
		return
	}
	if got := cliHelpByTitle(sections, terms, 3); len(got) > 0 {
		cliHelpPrint(got)
		return
	}
	hits := cliHelpSearch(sections, terms)
	if len(hits) == 0 {
		if lang == "en" {
			fmt.Printf("No CLI help topic or match for %q.\nRun reasonix docs to list the topics, or reasonix docs --all for the whole help.\n", topic)
		} else {
			fmt.Printf("CLI 帮助里没有找到「%s」。\n运行 reasonix docs 查看主题列表，或 reasonix docs --all 打印全文。\n", topic)
		}
		return
	}
	for _, hit := range hits {
		fmt.Println(hit)
	}
}

func cliHelpByTitle(sections []cliHelpSection, terms []string, level int) []cliHelpSection {
	var out []cliHelpSection
	for _, s := range sections {
		if s.level != level || !cliHelpContainsAll(strings.ToLower(s.title), terms) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// cliHelpSearch reports the chapters whose body holds every term as
// "title — first matching line", clipped so one result stays one line.
func cliHelpSearch(sections []cliHelpSection, terms []string) []string {
	if len(terms) == 0 {
		return nil
	}
	var out []string
	for _, s := range sections {
		if s.level != 2 {
			continue
		}
		excerpt := ""
		for line := range strings.SplitSeq(s.body, "\n") {
			if cliHelpContainsAll(strings.ToLower(line), terms) {
				excerpt = strings.TrimSpace(line)
				break
			}
		}
		if excerpt == "" {
			continue
		}
		if runes := []rune(excerpt); len(runes) > 160 {
			excerpt = string(runes[:160]) + "…"
		}
		out = append(out, s.title+" — "+excerpt)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func cliHelpContainsAll(text string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return true
}

func cliHelpPrint(sections []cliHelpSection) {
	for i, s := range sections {
		if i == 3 {
			fmt.Printf("… (%d more sections; run reasonix docs for the topic list)\n", len(sections)-i)
			return
		}
		if i > 0 {
			fmt.Println()
		}
		fmt.Println(s.body)
	}
}

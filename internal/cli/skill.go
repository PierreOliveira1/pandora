package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/PierreOliveira1/pandora/internal/core"
)

func newSkill(d deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Manage your skills and deliver them to your AI clients",
	}
	cmd.AddCommand(
		newSkillNew(d),
		newSkillAdd(d),
		newSkillCheck(d),
		newSkillUpdate(d),
		newSkillImport(d),
		newSkillList(d),
		newSkillRemove(d),
		newSkillSync(d),
	)
	return cmd
}

func newSkillNew(d deps) *cobra.Command {
	var description string
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Create a skill in your library",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			view, changes, err := d.core.CreateLibrarySkill(cmd.Context(), args[0], description)
			if view.Name != "" {
				fmt.Fprintf(d.stdout, "Created skill %s.\n", view.Name)
				fmt.Fprintf(d.stdout, "Edit %s, then run pandora skill sync to update your AI clients.\n", filepath.Join(view.Path, "SKILL.md"))
				printSkillChanges(d, changes)
				if len(view.Clients) == 0 {
					fmt.Fprintln(d.stdout, "No AI client with skills is connected: run pandora install.")
				}
			}
			return err
		},
	}
	cmd.Flags().StringVar(&description, "description", "", "what the skill does and when the AI should use it")
	cmd.MarkFlagRequired("description")
	return cmd
}

func newSkillList(d deps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your skills",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			views, err := d.core.LibrarySkills(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				if views == nil {
					views = []core.SkillView{}
				}
				return writeJSON(d.stdout, views)
			}
			if len(views) == 0 {
				fmt.Fprintln(d.stdout, "No skills yet. Create one with pandora skill new <name> --description \"...\".")
				return nil
			}
			writer := tabwriter.NewWriter(d.stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(writer, "NAME\tSOURCE\tSTATUS\tDESCRIPTION")
			for _, view := range views {
				source := view.Source
				if source == "" {
					source = "created here"
				}
				fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", view.Name, source, skillListStatus(view), skillDescription(view.Description))
			}
			return writer.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output JSON")
	return cmd
}

func newSkillRemove(d deps) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "remove <name>",
		Aliases: []string{"rm"},
		Short:   "Remove a skill from your library and AI clients",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			views, err := d.core.LibrarySkills(cmd.Context())
			if err != nil {
				return err
			}
			var view *core.SkillView
			for i := range views {
				if views[i].Name == args[0] {
					view = &views[i]
					break
				}
			}
			if view == nil {
				return fmt.Errorf("skill %s not found: run pandora skill list", args[0])
			}
			if !yes {
				if !isTerminal(d.stdin) {
					return fmt.Errorf("use --yes to remove skill %s: this deletes %s", args[0], view.Path)
				}
				fmt.Fprintf(d.stdout, "Remove skill %s and delete %s? [y/N] ", args[0], view.Path)
				confirmed, err := readConfirmation(d.stdin)
				if err != nil {
					return err
				}
				if !confirmed {
					fmt.Fprintln(d.stdout, "Cancelled.")
					return nil
				}
			}
			changes, err := d.core.RemoveLibrarySkill(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(d.stdout, "Removed skill %s.\n", args[0])
			printSkillChanges(d, changes)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func newSkillSync(d deps) *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Deliver your skills to the connected AI clients",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			changes, err := d.core.SyncLibrary(cmd.Context())
			printSkillChanges(d, changes)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				fmt.Fprintln(d.stdout, "All skills are up to date.")
			}
			return nil
		},
	}
}

func newSkillAdd(d deps) *cobra.Command {
	var ref string
	var requested []string
	var all bool
	var list bool
	cmd := &cobra.Command{
		Use:   "add <source>",
		Short: "Install skills from a source",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("finding the current directory: %w", err)
			}
			fmt.Fprintf(d.stderr, "Fetching %s...\n", args[0])
			fetch, err := d.core.FetchSkills(cmd.Context(), args[0], ref, cwd)
			if err != nil {
				return err
			}
			defer fetch.Close()

			if list {
				printSkillOfferList(d, fetch.Skills)
				return nil
			}
			selected, err := selectSkillOffers(fetch.Skills, requested, all)
			if err != nil {
				return err
			}
			printSkillAddSummary(d, fetch, selected)
			if !userAtTerminal(d.stdin) {
				return onlyTheUser("installing skills needs the user's confirmation: ask the user to run this command in their own terminal")
			}
			fmt.Fprintf(d.stdout, "Install %d skill(s)? [y/N] ", len(selected))
			confirmed, err := readConfirmation(d.stdin)
			if err != nil {
				return err
			}
			if !confirmed {
				fmt.Fprintln(d.stdout, "Cancelled.")
				return nil
			}
			names := make([]string, len(selected))
			for index, offer := range selected {
				names[index] = offer.Name
			}
			changes, err := d.core.AddSkills(cmd.Context(), fetch, names)
			if err != nil {
				return err
			}
			for _, name := range names {
				fmt.Fprintf(d.stdout, "Installed %s.\n", name)
			}
			printSkillChanges(d, changes)
			return nil
		},
	}
	cmd.Flags().StringVar(&ref, "ref", "", "git ref to install")
	cmd.Flags().StringArrayVar(&requested, "skill", nil, "install only this skill (repeatable)")
	cmd.Flags().BoolVar(&all, "all", false, "install every valid skill in the source")
	cmd.Flags().BoolVar(&list, "list", false, "list the skills in the source")
	return cmd
}

func newSkillCheck(d deps) *cobra.Command {
	return &cobra.Command{
		Use:   "check [name...]",
		Short: "Check installed skills for updates",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			updates, err := d.core.CheckSkillUpdates(cmd.Context(), args)
			if err != nil {
				return err
			}
			defer updates.Close()
			if len(updates.Updates) == 0 {
				fmt.Fprintln(d.stdout, "All skills are up to date.")
				return nil
			}
			printSkillUpdates(d, updates.Updates)
			fmt.Fprintln(d.stdout, "Run pandora skill update to install the new versions.")
			return nil
		},
	}
}

func newSkillUpdate(d deps) *cobra.Command {
	return &cobra.Command{
		Use:   "update [name...]",
		Short: "Install the available skill updates",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			updates, err := d.core.CheckSkillUpdates(cmd.Context(), args)
			if err != nil {
				return err
			}
			defer updates.Close()
			if len(updates.Updates) == 0 {
				fmt.Fprintln(d.stdout, "All skills are up to date.")
				return nil
			}
			printSkillUpdates(d, updates.Updates)
			names := make([]string, 0, len(updates.Updates))
			for _, update := range updates.Updates {
				if update.Problem == "" {
					names = append(names, update.Name)
				}
			}
			if len(names) == 0 {
				return nil
			}
			if !userAtTerminal(d.stdin) {
				return onlyTheUser("updating skills needs the user's confirmation: ask the user to run this command in their own terminal")
			}
			fmt.Fprintf(d.stdout, "Update %d skill(s)? [y/N] ", len(names))
			confirmed, err := readConfirmation(d.stdin)
			if err != nil {
				return err
			}
			if !confirmed {
				fmt.Fprintln(d.stdout, "Cancelled.")
				return nil
			}
			changes, err := d.core.ApplySkillUpdates(cmd.Context(), updates, names)
			if err != nil {
				return err
			}
			for _, name := range names {
				fmt.Fprintf(d.stdout, "Updated %s.\n", name)
			}
			printSkillChanges(d, changes)
			return nil
		},
	}
}

func newSkillImport(d deps) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "import [name...]",
		Short: "Import skills already installed in your AI clients",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			importable, err := d.core.ImportableSkills(cmd.Context())
			if err != nil {
				return err
			}
			if len(args) == 0 && !all {
				if len(importable) == 0 {
					fmt.Fprintln(d.stdout, "No skills to import.")
					return nil
				}
				writer := tabwriter.NewWriter(d.stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(writer, "NAME\tFOUND IN\tDESCRIPTION")
				for _, skill := range importable {
					description := skillDescription(skill.Description)
					if skill.Problem != "" {
						description = skill.Problem
					}
					fmt.Fprintf(writer, "%s\t%s\t%s\n", skill.Name, skill.Client, description)
				}
				if err := writer.Flush(); err != nil {
					return err
				}
				fmt.Fprintln(d.stdout, "Import with pandora skill import <name> or --all.")
				return nil
			}

			names := make([]string, 0, len(args))
			seen := make(map[string]bool, len(args))
			byName := make(map[string]core.SkillImport, len(importable))
			for _, skill := range importable {
				byName[skill.Name] = skill
			}
			if all {
				for _, skill := range importable {
					if skill.Problem == "" {
						names = append(names, skill.Name)
						seen[skill.Name] = true
					}
				}
			} else {
				for _, name := range args {
					if seen[name] {
						continue
					}
					seen[name] = true
					names = append(names, name)
				}
			}
			if len(names) == 0 {
				fmt.Fprintln(d.stdout, "No skills to import.")
				return nil
			}
			changes, err := d.core.ImportSkills(cmd.Context(), names)
			if err != nil {
				return err
			}
			for _, name := range names {
				skill := byName[name]
				fmt.Fprintf(d.stdout, "Imported %s from %s.\n", name, skill.Client)
			}
			printSkillChanges(d, changes)
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "import every available skill")
	return cmd
}

func printSkillOfferList(d deps, offers []core.SkillOffer) {
	writer := tabwriter.NewWriter(d.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tDESCRIPTION")
	for _, offer := range offers {
		description := skillDescription(offer.Description)
		if offer.Problem != "" {
			description = "invalid: " + offer.Problem
		}
		fmt.Fprintf(writer, "%s\t%s\n", offer.Name, description)
	}
	_ = writer.Flush()
}

func selectSkillOffers(offers []core.SkillOffer, requested []string, all bool) ([]core.SkillOffer, error) {
	byName := make(map[string]core.SkillOffer, len(offers))
	valid := make([]core.SkillOffer, 0, len(offers))
	for _, offer := range offers {
		byName[offer.Name] = offer
		if offer.Problem == "" {
			valid = append(valid, offer)
		}
	}
	if len(requested) > 0 {
		selected := make([]core.SkillOffer, 0, len(requested))
		seen := make(map[string]bool, len(requested))
		for _, name := range requested {
			if seen[name] {
				continue
			}
			seen[name] = true
			offer, ok := byName[name]
			if !ok {
				return nil, fmt.Errorf("skill %s is not in this source", name)
			}
			selected = append(selected, offer)
		}
		return selected, nil
	}
	if all {
		if len(valid) == 0 {
			return nil, errors.New("this source has no valid skills")
		}
		return valid, nil
	}
	if len(valid) == 1 {
		return valid, nil
	}
	var message strings.Builder
	fmt.Fprintf(&message, "this source has %d skills: choose with --skill <name> or --all", len(valid))
	for _, offer := range valid {
		fmt.Fprintf(&message, "\n  %s  %s", offer.Name, skillDescription(offer.Description))
	}
	return nil, errors.New(message.String())
}

func printSkillAddSummary(d deps, fetch *core.SkillFetch, selected []core.SkillOffer) {
	fmt.Fprintf(d.stdout, "From %s", fetch.Source)
	if fetch.Commit != "" {
		fmt.Fprintf(d.stdout, " (commit %s)", shortSkillCommit(fetch.Commit))
	}
	fmt.Fprintln(d.stdout)
	fmt.Fprintln(d.stdout)
	for _, offer := range selected {
		fmt.Fprintf(d.stdout, "%s: %s\n", offer.Name, offer.Description)
		for _, file := range offer.Files {
			suffix := ""
			if file.Script {
				suffix = " (script)"
			}
			fmt.Fprintf(d.stdout, "  %s%s\n", file.Path, suffix)
		}
		if offer.Replaces {
			fmt.Fprintln(d.stdout, "  replaces the version in your library")
		}
	}
	fmt.Fprintln(d.stdout, "Skills are instructions your AI follows, and scripts it may run. Install only from sources you trust.")
}

func printSkillUpdates(d deps, updates []core.SkillUpdate) {
	for _, update := range updates {
		printSkillUpdate(d, update)
	}
}

func printSkillUpdate(d deps, update core.SkillUpdate) {
	line := fmt.Sprintf("%s (%s)", update.Name, update.Source)
	switch {
	case update.From != "" && update.To != "":
		line += fmt.Sprintf(": %s -> %s", update.From, update.To)
	case update.From != "":
		line += ": " + update.From
	case update.To != "":
		line += ": " + update.To
	}
	fmt.Fprintln(d.stdout, line)
	for _, change := range update.Changes {
		suffix := ""
		if change.Script && change.Change != "removed" {
			suffix = " (script)"
		}
		fmt.Fprintf(d.stdout, "  %s %s%s\n", change.Change, change.Path, suffix)
	}
	if update.LocalEdits {
		fmt.Fprintln(d.stdout, "  your edits to this skill will be replaced")
	}
	if update.Problem != "" {
		fmt.Fprintf(d.stdout, "  problem: %s\n", update.Problem)
	}
}

func shortSkillCommit(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

func printSkillChanges(d deps, changes []core.SkillChange) {
	for _, change := range changes {
		switch change.Action {
		case "added":
			fmt.Fprintf(d.stdout, "%s: added to %s\n", change.Skill, change.Client)
		case "updated":
			fmt.Fprintf(d.stdout, "%s: updated in %s\n", change.Skill, change.Client)
		case "removed":
			fmt.Fprintf(d.stdout, "%s: removed from %s\n", change.Skill, change.Client)
		case "conflict":
			fmt.Fprintf(d.stdout, "%s: not delivered to %s: %s\n", change.Skill, change.Client, change.Detail)
		case "skipped":
			fmt.Fprintf(d.stdout, "%s: skipped: %s\n", change.Skill, change.Detail)
		}
	}
}

func skillListStatus(view core.SkillView) string {
	if view.Problem != "" {
		return "invalid: " + view.Problem
	}
	if len(view.Clients) == 0 {
		return "not delivered: run pandora install"
	}
	for _, client := range view.Clients {
		if client.Status == "conflict" {
			return "conflict in " + client.Client
		}
	}
	for _, client := range view.Clients {
		if client.Status == "missing" || client.Status == "outdated" {
			return "needs sync: run pandora skill sync"
		}
	}
	if view.Edited {
		return "ok, edited"
	}
	return "ok"
}

func skillDescription(description string) string {
	description = strings.Join(strings.Fields(description), " ")
	runes := []rune(description)
	if len(runes) <= 60 {
		return description
	}
	return string(runes[:60]) + "..."
}

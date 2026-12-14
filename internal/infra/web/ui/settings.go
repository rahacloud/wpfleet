package ui

import "strings"

// SettingInput is how the settings page asks for one setting.
type SettingInput string

// The inputs of the settings page.
const (
	// InputSwitch is a choice of on or off.
	InputSwitch SettingInput = "switch"
	// InputNumber is a whole number within Min and Max.
	InputNumber SettingInput = "number"
	// InputText is one line of text, such as 256Mi.
	InputText SettingInput = "text"
	// InputList is one entry per line, such as host names.
	InputList SettingInput = "list"
	// InputCode is free text of several lines, such as php.ini lines; it may
	// be empty.
	InputCode SettingInput = "code"
)

// SettingsView is the settings page of a site in an environment.
type SettingsView struct {
	// Env and Site name the site; EnvLabel names the environment to people.
	Env, Site, EnvLabel string
	// Live says the environment is the one visitors see.
	Live bool
	// CSRF is the session's token.
	CSRF string
	// Hash is the hash of the site's values the form was filled from: its
	// values files and the chart's defaults. A save whose values no longer
	// have it, or that does not send it, is refused.
	Hash string
	// Engineering shows each setting's key in the values, for people with
	// deploy.
	Engineering bool
	// Groups are the settings, in the order the page shows them.
	Groups []SettingsGroup
	// Error says why nothing was saved; empty when nothing went wrong.
	Error string
	// Notice says something that is not an error, such as that nothing
	// changed.
	Notice string
}

// SettingsGroup is one titled group of settings.
type SettingsGroup struct {
	// Title heads the group.
	Title string
	// Fields are its settings.
	Fields []SettingsField
}

// SettingsField is one setting of the form.
type SettingsField struct {
	// Path is the setting's key in the values, which is also the form
	// field's name.
	Path string
	// Label and Help say what it is, in the person's language.
	Label, Help string
	// Input is how the page asks for it.
	Input SettingInput
	// Value is the value as text: a list one entry per line, a switch
	// "true" or "false".
	Value string
	// Min and Max bound a number.
	Min, Max int
	// Least is the smallest amount a quantity accepts, such as 64Mi; empty
	// for the other inputs.
	Least string
	// Inherited says the site file does not set it itself.
	Inherited bool
	// Ignored says the chart ignores the setting given the others, so the
	// page shows it read-only.
	Ignored bool
	// Error says why the value was refused; empty when it was not.
	Error string
}

// ID is the field's HTML id.
func (f SettingsField) ID() string {
	return "setting-" + strings.ReplaceAll(f.Path, ".", "-")
}

// On says a switch is on.
func (f SettingsField) On() bool {
	return f.Value == "true"
}

// describedBy lists the ids that describe the field: its error first, then
// its help.
func (f SettingsField) describedBy() string {
	if f.Error != "" {
		return f.ID() + "-error " + f.ID() + "-help"
	}

	return f.ID() + "-help"
}

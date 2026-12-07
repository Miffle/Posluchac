//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const urlSchemeName = "posluchac"

// registerURLProtocol registers the posluchac:// URI scheme in HKCU\Software\Classes
// so browsers can launch Posluchac without administrator privileges.
func registerURLProtocol() error {
	exePath, err := os.Executable()
	if err != nil {
		return err
	}

	baseKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+urlSchemeName, registry.SET_VALUE)
	if err != nil {
		return err
	}
	_ = baseKey.SetStringValue("", "URL:Posluchac Protocol")
	_ = baseKey.SetStringValue("URL Protocol", "")
	baseKey.Close()

	iconKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+urlSchemeName+`\DefaultIcon`, registry.SET_VALUE)
	if err == nil {
		_ = iconKey.SetStringValue("", fmt.Sprintf(`"%s",0`, exePath))
		iconKey.Close()
	}

	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+urlSchemeName+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer cmdKey.Close()

	return cmdKey.SetStringValue("", fmt.Sprintf(`"%s" "%%1"`, exePath))
}

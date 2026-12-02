// Package secretsfile loads secrets that the Secrets Store CSI driver mounts from Azure Key Vault.
package secretsfile

import (
	"encoding/json"
	"fmt"
	"os"
)

// Load reads a flat JSON object from path and exports every entry as an env var.
// It returns the number of entries loaded, or (0, nil) if the file does not exist.
func Load(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return 0, fmt.Errorf("parse %s: %w", path, err)
	}
	for k, v := range data {
		s, ok := v.(string)
		if !ok {
			s = fmt.Sprintf("%v", v)
		}
		if err := os.Setenv(k, s); err != nil {
			return 0, err
		}
	}
	return len(data), nil
}

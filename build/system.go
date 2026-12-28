package build

import (
	"encoding/json"
	"errors"

	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/spec"
)

// system is what the `os` of the stack's source says of the image (D-SRC-2), and what the box itself says.
type system struct {
	manager    spec.PackageManager
	user       string // the box's user; empty where the image has none beside root
	init       string // the name of the init that runs in a container
	format     string // the format of its service files
	unitDir    string
	entrypoint []string // what the box itself says
	initStart  []string // the command of the init
}

// systemOf reads it from the input, which holds all of it (D-FORM-2).
func systemOf(in spec.BuildInput) (system, error) {
	var os spec.Os
	var init struct {
		Format     string   `json:"format"`
		UnitDir    string   `json:"unit_dir"`
		Entrypoint []string `json:"entrypoint"`
	}
	s := system{}
	if err := errors.Join(decode(in.Os, &os), decode(in.Init, &init), decode(in.Entrypoint, &s.entrypoint)); err != nil {
		return s, callerror.Errorf("invalid", "%s", err)
	}
	s.manager, s.user = os.Package_manager, string(os.Base_user)
	s.init, s.format, s.unitDir, s.initStart = string(os.Init.Container), init.Format, init.UnitDir, init.Entrypoint
	return s, nil
}

func decode(value, into any) error {
	written, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(written, into)
}

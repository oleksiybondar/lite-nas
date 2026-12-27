// Command migrate-nfs converts a Linux NFS export table into a reviewable LiteNAS Ganesha configuration.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"lite-nas/shared/nfsmigration"
)

func main() {
	root := flag.String("nfs-root", "", "require the legacy fsid=0 export to match this host root")
	bind := flag.String("bind-address", "", "single listener IP to use if [nfsd] host is empty, or to override it explicitly")
	exportsFile := flag.String("exports-file", "", "read a saved exports file instead of running exportfs")
	exportsFormat := flag.String("exports-format", string(nfsmigration.ActiveExports), "format of --exports-file: active or file")
	confDump := flag.String("nfs-conf-dump", "", "read saved nfsconf --dump output instead of reading the host configuration")
	output := flag.String("output", "", "write to a new file, or stdout if omitted")
	flag.Parse()

	if err := run(*root, *bind, *exportsFile, *confDump, *output, nfsmigration.ExportFormat(*exportsFormat)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run reads the legacy sources and writes the candidate only after successful conversion.
func run(root, bind, exportsFile, confDump, output string, format nfsmigration.ExportFormat) error {
	if exportsFile == "" && format != nfsmigration.ActiveExports {
		return errors.New("--exports-format file requires --exports-file")
	}
	exports, err := source(exportsFile, "exportfs", "-v")
	if err != nil {
		return err
	}
	dump, err := source(confDump, "nfsconf", "--dump")
	if err != nil {
		return err
	}
	config, notes, err := nfsmigration.Convert(root, bind, string(exports), string(dump), format)
	if err != nil {
		return err
	}
	for _, note := range notes {
		fmt.Fprintln(os.Stderr, note)
	}
	if output == "" {
		_, err := io.WriteString(os.Stdout, config)
		return err
	}
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := io.WriteString(file, config)
	return errors.Join(writeErr, file.Close())
}

// source reads an offline capture or the live read-only nfs-utils command.
func source(path, command string, args ...string) ([]byte, error) {
	if path != "" {
		return os.ReadFile(path)
	}
	process := exec.Command(command, args...)
	process.Env = append(os.Environ(), "LC_ALL=C")
	process.Stderr = os.Stderr
	data, err := process.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", command, strings.Join(args, " "), err)
	}
	return data, nil
}

module github.com/castrowithcee/qatlas-crew

go 1.26.8

require (
	github.com/castrowithcee/qatlas-kit v0.56.0
	github.com/creack/pty v1.1.24
	github.com/pelletier/go-toml/v2 v2.4.3
	github.com/spf13/cobra v1.10.2
	go.mitchellh.com/libghostty v0.0.0-20261210190507-cb560b30038f
	go.yaml.in/yaml/v3 v3.0.6
	golang.org/x/crypto v0.61.0
	golang.org/x/sys v0.51.0
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	golang.org/x/term v0.49.0 // indirect
)

tool github.com/castrowithcee/qatlas-kit/cmd/releasebuild

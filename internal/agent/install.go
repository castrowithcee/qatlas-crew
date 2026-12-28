package agent

// The official ways to install the agents. Every command is copied from the
// page of its vendor named in Source and is never fetched at run time.

// Way installs an agent on one system.
type Way struct {
	Command string // as the vendor writes it, empty if there is no official way
	Source  string // the page the command comes from
	Shell   string // "sh" or "powershell"
	// Package is the npm package the command installs, empty for other ways.
	Package string
	// Runtime is what has to be there first, empty for nothing: "node" or "winget".
	Runtime    string
	MinVersion string // of the runtime, empty if the vendor names none
	Root       bool   // the command needs root or administrator rights
}

// InstallWay returns the address of the installation guide of the agent that
// name stands for, empty for an unknown one, and its way on a system. The way
// has no command if the vendor documents none for that system.
func (c *Catalog) InstallWay(name, goos string) (guide string, way Way) {
	in := installs[c.byName(name)]
	switch goos {
	case "linux":
		way = in.linux
	case "darwin":
		way = in.macos
	case "windows":
		way = in.windows
	}
	return in.guide, way
}

type install struct {
	guide                 string
	linux, macos, windows Way
}

// scripts are installers of the vendor: one for Linux and macOS, one for Windows.
func scripts(guide, unix, windows string) install {
	sh := Way{Command: unix, Source: guide, Shell: "sh"}
	return install{guide: guide, linux: sh, macos: sh,
		windows: Way{Command: windows, Source: guide, Shell: "powershell"}}
}

// npmInstall installs the same package on every system.
func npmInstall(guide, pkg, minNode string) install {
	sh := Way{Command: "npm install -g " + pkg, Source: guide, Shell: "sh",
		Package: pkg, Runtime: "node", MinVersion: minNode}
	ps := sh
	ps.Shell = "powershell"
	return install{guide: guide, linux: sh, macos: sh, windows: ps}
}

// needs returns in with the runtime that its installers require.
func (in install) needs(runtime, minVersion string) install {
	for _, w := range []*Way{&in.linux, &in.macos, &in.windows} {
		w.Runtime, w.MinVersion = runtime, minVersion
	}
	return in
}

var installs = map[string]install{
	"agy": scripts("https://antigravity.google/docs/getting-started/?tab=cli",
		"curl -fsSL https://antigravity.google/cli/install.sh | bash",
		"irm https://antigravity.google/cli/install.ps1 | iex"),
	"amp": scripts("https://ampcode.com/docs/markdown/cli",
		"curl -fsSL https://ampcode.com/install.sh | bash",
		`powershell -c "irm https://ampcode.com/install.ps1 | iex"`),
	"claude": scripts("https://code.claude.com/docs/en/setup",
		"curl -fsSL https://claude.ai/install.sh | bash",
		"irm https://claude.ai/install.ps1 | iex"),
	"cline": npmInstall("https://docs.cline.bot/getting-started/installing-cline", "cline", "20"),
	"codex": scripts("https://github.com/openai/codex",
		"curl -fsSL https://chatgpt.com/codex/install.sh | sh",
		`powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"`),
	"copilot": copilotInstall(),
	// The vendor moved its documentation to docs.grok.com; its installer of
	// Grok Build does not install cursor-agent.
	"cursor": scripts("https://docs.grok.com/build/agents-window/cloud-agent/self-hosted",
		"curl https://cursor.com/install -fsS | bash",
		"irm 'https://cursor.com/install?win32=true' | iex"),
	"devin": scripts("https://docs.devin.ai/cli",
		"curl -fsSL https://cli.devin.ai/install.sh | bash",
		"irm https://static.devin.ai/cli/setup.ps1 | iex"),
	"droid": scripts("https://docs.factory.com/droid-cli/quickstart",
		"curl -fsSL https://app.factory.ai/cli | sh",
		"irm https://app.factory.ai/cli/windows | iex"),
	"gemini": npmInstall("https://geminicli.com/docs/get-started/installation/", "@google/gemini-cli", "20"),
	"grok": scripts("https://docs.grok.com/build/overview",
		"curl -fsSL https://x.ai/cli/unified/install.sh | bash",
		"irm https://x.ai/cli/unified/install.ps1 | iex"),
	"hermes": scripts("https://hermesagent.com/docs/getting-started/installation",
		"curl -fsSL https://hermesagent.com/install.sh | bash",
		"iex (irm https://hermesagent.com/install.ps1)"),
	"kilo": npmInstall("https://kilo.ai/docs/code-with-ai/platforms/cli", "@kilocode/cli", ""),
	"kimi": scripts("https://github.com/MoonshotAI/kimi-code",
		"curl -fsSL https://code.kimi.com/kimi-code/install.sh | bash",
		"irm https://code.kimi.com/kimi-code/install.ps1 | iex"),
	"kiro": kiroInstall(),
	// The page says 22.19, the engines of the package ask for more.
	"letta": npmInstall("https://docs.letta.com/quickstart", "@letta-ai/letta-code", "22.23.4"),
	"maki": scripts("https://github.com/tontinton/maki",
		"curl -fsSL https://maki.sh/install.sh | sh",
		"irm https://maki.sh/install.ps1 | iex"),
	"mastracode": npmInstall("https://code.mastra.ai/", "mastracode", "22.19.0"),
	"muse": scripts("https://dev.meta.ai/docs/muse-code",
		"curl -fsSL https://dev.meta.ai/install.sh | bash",
		"irm https://dev.meta.ai/install.ps1 | iex"),
	"omp": scripts("https://github.com/can1357/oh-my-pi",
		"curl -fsSL https://omp.sh/install | sh",
		"irm https://omp.sh/install.ps1 | iex"),
	"opencode": opencodeInstall(),
	// The installers can set up Node themselves, which may ask for root.
	"pi": scripts("https://pi.dev",
		"curl -fsSL https://pi.dev/install.sh | sh",
		"irm https://pi.dev/install.ps1 | iex").needs("node", "22.19"),
	"qodercli": scripts("https://qoder.com/cli",
		"curl -fsSL https://qoder.com/install | bash",
		"irm https://qoder.com/install.ps1 | iex"),
	"qwen": scripts("https://github.com/QwenLM/qwen-code",
		"curl -fsSL https://qwen-code-assets.oss-cn-hangzhou.aliyuncs.com/installation/install-qwen-standalone.sh | bash",
		"irm https://qwen-code-assets.oss-cn-hangzhou.aliyuncs.com/installation/install-qwen-standalone.ps1 | iex"),
}

// copilotInstall uses the script where there is one and winget on Windows.
func copilotInstall() install {
	const guide = "https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/install-copilot-cli"
	in := scripts(guide, "curl -fsSL https://gh.io/copilot-install | bash", "winget install GitHub.Copilot")
	in.windows.Runtime = "winget"
	return in
}

// kiroInstall notes that the Windows installer puts Kiro into Program Files.
func kiroInstall() install {
	in := scripts("https://kiro.dev/docs/getting-started/installation/",
		"curl -fsSL https://cli.kiro.dev/install | bash",
		"irm 'https://cli.kiro.dev/install.ps1' | iex")
	in.windows.Root = true
	return in
}

// opencodeInstall has no way for Windows: the page says that Windows package
// managers are not supported and offers only a download.
func opencodeInstall() install {
	in := scripts("https://opencode.ai/docs/", "curl -fsSL https://opencode.ai/v2/install | bash", "")
	in.windows = Way{}
	return in
}

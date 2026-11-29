package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	distribution "github.com/DeliciousBuding/rclonego"
	"github.com/DeliciousBuding/rclonego/internal/api"
	"github.com/DeliciousBuding/rclonego/internal/core"
	"github.com/DeliciousBuding/rclonego/internal/session"
	"github.com/DeliciousBuding/rclonego/internal/version"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"
)

const appVersion = version.Version

const cliHelp = `RcloneGo — Local transfer & verification workspace / 本机数据工作台

Usage / 用法:
  rclonego                         Open native desktop app / 打开原生客户端
  rclonego serve [flags]           Run local API and scheduler only / 仅运行本机 API 与调度器
  rclonego <command> [options]

Status & Health / 状态与健康:
  health                           Check service readiness (/api/v1/health) / 检查服务就绪态
  status                           Overview of active transfer and queue / 查看上传和队列状态
  doctor                           Engine and platform diagnostics / 引擎与平台诊断
  resources                        Process CPU/memory and threads / 查看进程资源和线程
  diagnostics --json               Redacted aggregate diagnostics / 导出脱敏诊断数据

Tasks / 任务队列:
  jobs [list]                      List queue and recent jobs / 列出任务
  jobs show <id>                   Show full job state / 查看任务详情
  jobs add --name <n> --source <s> --destination <d>
           [--operation copy|copyto|sync|check] [--transfers 2] [--checkers 4]
           [--bandwidth 4M] [--checksum] [--allow-delete] [--preview-id <id>]
           [--chunk-size 16M] [--buffer-size 8M] [--cpu-parallelism 2]
           [--include <rule>] [--exclude <rule>] [--immutable]
           [--at <RFC3339>] [--idempotency-key <key>]
  jobs add --file <task.json|->    Create job from JSON file or stdin / 从 JSON 创建任务
  jobs preview --file <json|->     Dry-run preview (required for sync) / 预览变更
  jobs wait <id>                   Wait for a job to finish / 等待单任务完成
  jobs edit <id> --file <json|->   Update pending job parameters / 调整等待任务参数
  jobs pause|retry|cancel|delete <id>
  jobs up|down <id>                Reorder pending jobs / 调整等待顺序
  jobs log <id>                    Read job log / 查看任务日志
  queue pause|resume|recover       Pause, resume or recover scheduler / 队列控制
  bandwidth <id> <4M|off>          Adjust live bandwidth limit / 调整运行限速

Workflows, Runs & Automations / 工作流、执行与自动任务:
  workflows list|save --file <json|->|run <id> [--idempotency-key <k>]|delete <id>
  runs list [--offset 0 --limit 100]
  runs report|wait|watch|pause|resume|retry|cancel <id>
  automations list|save --file <json|->|edit <id> --file <json|->|delete|trigger <id>
  events [--after <cursor>] [--limit <count>]
  events watch [--after <cursor>]  Stream events (NDJSON with --json) / 持续观察事件
  workflow --name <n> --source <dir> --destination <dst> --idempotency-key <k> [--proof <json>]

Files, Mounts & Accounts / 文件、挂载与账户:
  browse <abs-local|remote:path> [--directories --offset 0 --limit 100]
  usage <abs-local|remote:path>    On-demand directory statistics / 按需统计目录大小
  files preview <path>             Preview text or image (owner token) / 预览文本或图片
  files mkdir|rename|delete --file <json|->
  mounts [list]|targets|start <id>|stop <id>|cache <id>
  offline --file <copy.json|->     Queue an offline copy / 创建离线副本任务
  remotes [list]|reconnect <name>
  accounts quota <name>|info <name>|providers|create --file <json|->|show <id>|answer <id> --stdin|cancel <id>

Engine, Settings, Security & Contracts / 引擎、设置、令牌与契约:
  engine status|install [--archive <zip>]|select <path>
  settings [--file <json|->]       Read or update defaults/appearance / 查看或保存默认设置
  theme [light|dark|system]        Get or set appearance / 查看或切换外观
  tokens read [--ttl 3600]|tasks --file <grant.json|->|revoke <id>
  external --file <json|->         Configure observed external RC / 配置外部观察
  handoff status|preview --file <json|->|begin --file <json|->|return
  logs cleanup                     Clean expired task logs / 清理任务日志
  api                              Show API capabilities / 查看 API 能力
  schema                           Print offline OpenAPI contract / 离线输出 OpenAPI 契约
  licenses                         Print embedded license notices / 离线查看嵌入许可文本

Global Options / 通用选项:
  --api <URL>       Loopback API URL (default: auto-discover or RCLONEGO_API)
  --json            Structured JSON output for agents and scripts
  --timeout <dur>   Request/wait timeout (default: 15s; 1h for wait/watch; 10m for engine install)
  --help            Show this help
  --version         Show version

Copy never deletes; sync requires a matching preview_id and --allow-delete.
`

type cliOptions struct {
	api             string
	json            bool
	timeout         time.Duration
	timeoutExplicit bool
}

func IsCLI(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "status", "health", "jobs", "mounts", "remotes", "queue", "theme", "api", "help", "--help", "-h", "--version":
		return true
	case "resources", "bandwidth", "workflow", "workflows", "runs", "doctor", "settings", "external", "engine", "accounts", "handoff", "events", "schema", "diagnostics", "licenses", "browse", "usage", "automations", "tokens", "offline", "logs", "files":
		return true
	case "--api", "--json", "--timeout":
		return true
	}
	return false
}

func Run(args []string, stdout, stderr io.Writer) int {
	options := cliOptions{api: os.Getenv("RCLONEGO_API"), timeout: 15 * time.Second}
	command, err := parseCLIOptions(args, &options)
	if err != nil {
		return cliError(stderr, options.json, err)
	}
	if len(command) == 0 || command[0] == "help" || contains(command, "--help") || contains(command, "-h") {
		fmt.Fprint(stdout, cliHelp)
		return 0
	}
	if command[0] == "--version" {
		fmt.Fprintln(stdout, appVersion)
		return 0
	}
	if command[0] == "licenses" {
		if len(command) != 1 {
			return cliError(stderr, options.json, errors.New("licenses takes no arguments"))
		}
		documents := distribution.LicenseDocuments()
		if options.json {
			_ = json.NewEncoder(stdout).Encode(documents)
			return 0
		}
		names := make([]string, 0, len(documents))
		for name := range documents {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintf(stdout, "%s\n\n%s\n", name, documents[name])
		}
		return 0
	}
	if command[0] == "schema" {
		if len(command) != 1 {
			return cliError(stderr, options.json, errors.New("schema takes no arguments"))
		}
		fmt.Fprintln(stdout, string(api.Contract()))
		return 0
	}
	if len(command) > 1 && command[0] == "engine" && command[1] == "install" && !options.timeoutExplicit {
		options.timeout = 10 * time.Minute
	}
	if !options.timeoutExplicit && ((len(command) > 1 && command[0] == "events" && command[1] == "watch") ||
		(len(command) == 3 && command[0] == "runs" && (command[1] == "wait" || command[1] == "watch")) ||
		(len(command) == 3 && command[0] == "jobs" && command[1] == "wait")) {
		options.timeout = time.Hour
	}
	if options.api == "" {
		dir, err := session.DataDir()
		if err != nil {
			return cliError(stderr, options.json, err)
		}
		info, err := session.DiscoverInfo(dir)
		if err != nil {
			return cliError(stderr, options.json, errors.New("no running instance; start rclonego or rclonego serve"))
		}
		options.api = info.API
	}
	endpoint, err := url.Parse(options.api)
	if err != nil || (endpoint.Scheme != "http" && endpoint.Scheme != "https") || endpoint.Host == "" {
		return cliError(stderr, options.json, errors.New("--api must be an HTTP URL"))
	}
	if !loopbackHost(endpoint.Hostname()) {
		return cliError(stderr, options.json, errors.New("--api must point to localhost"))
	}
	method, path, body, key, err := cliRequest(command)
	if err != nil {
		return cliError(stderr, options.json, err)
	}
	signalCtx, signalCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer signalCancel()
	ctx, cancel := context.WithTimeout(signalCtx, options.timeout)
	defer cancel()
	if len(command) == 3 && command[0] == "runs" && (command[1] == "wait" || command[1] == "watch") {
		return waitRun(ctx, options, command, stdout, stderr)
	}
	if len(command) == 3 && command[0] == "jobs" && command[1] == "wait" {
		return waitJob(ctx, options, command, stdout, stderr)
	}
	if len(command) > 1 && command[0] == "events" && command[1] == "watch" {
		return watchEvents(ctx, options, path, stdout, stderr)
	}
	raw, err := callAPI(ctx, options.api, method, path, body, key)
	if err != nil {
		return cliError(stderr, options.json, err)
	}
	if options.json {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			return cliError(stderr, true, err)
		}
		fmt.Fprintln(stdout, pretty.String())
		return 0
	}
	if err := printCLIResult(stdout, command, raw); err != nil {
		return cliError(stderr, false, err)
	}
	return 0
}

func parseCLIOptions(args []string, options *cliOptions) ([]string, error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, inline := strings.Cut(arg, "=")
		switch name {
		case "--json":
			if inline {
				return nil, errors.New("--json does not take a value")
			}
			options.json = true
		case "--api", "--timeout":
			if !inline {
				i++
				if i >= len(args) {
					return nil, fmt.Errorf("%s requires a value", name)
				}
				value = args[i]
			}
			if name == "--api" {
				options.api = value
			} else {
				duration, err := time.ParseDuration(value)
				if err != nil || duration <= 0 {
					return nil, errors.New("--timeout must be a positive duration")
				}
				options.timeout = duration
				options.timeoutExplicit = true
			}
		default:
			rest = append(rest, arg)
		}
	}
	return rest, nil
}

func loopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func cliRequest(args []string) (method, path string, body any, key string, err error) {
	if args[0] == "browse" || args[0] == "usage" || args[0] == "tokens" || args[0] == "automations" || args[0] == "offline" || args[0] == "logs" || len(args) == 3 && args[0] == "mounts" && args[1] == "cache" {
		return agentRequest(args)
	}
	if args[0] == "engine" || args[0] == "accounts" || args[0] == "handoff" {
		return setupRequest(args)
	}
	if args[0] == "workflows" || args[0] == "runs" || args[0] == "doctor" {
		return executionRequest(args)
	}
	method = http.MethodGet
	exact := func(n int) bool {
		if len(args) != n {
			err = fmt.Errorf("invalid arguments for %s; use --help", args[0])
			return false
		}
		return true
	}
	switch args[0] {
	case "diagnostics":
		if exact(1) {
			path = "/api/v1/diagnostics"
		}
	case "events":
		set := flag.NewFlagSet("events", flag.ContinueOnError)
		set.SetOutput(io.Discard)
		after := set.Int64("after", 0, "")
		limit := set.Int("limit", 100, "")
		eventArgs, watch := args[1:], false
		if len(eventArgs) > 0 && eventArgs[0] == "watch" {
			eventArgs, watch = eventArgs[1:], true
		}
		err = set.Parse(eventArgs)
		if err == nil && set.NArg() != 0 {
			err = errors.New("unexpected event arguments")
		}
		path = fmt.Sprintf("/api/v1/events?after=%d&limit=%d", *after, *limit)
		if watch {
			path = fmt.Sprintf("/api/v1/events/watch?after=%d&limit=%d", *after, *limit)
		}
	case "settings", "external":
		path = "/api/v1/settings"
		if args[0] == "external" {
			path = "/api/v1/external"
		}
		if len(args) == 1 && args[0] == "settings" {
			break
		}
		if len(args) != 3 || args[1] != "--file" {
			err = fmt.Errorf("%s requires --file <JSON>", args[0])
			break
		}
		var value json.RawMessage
		err = readCommandFile(args[2], &value)
		body = value
		method = http.MethodPut
	case "health":
		if exact(1) {
			path = "/api/v1/health"
		}
	case "workflow":
		set := flag.NewFlagSet("workflow", flag.ContinueOnError)
		set.SetOutput(io.Discard)
		request := core.WorkflowRequest{}
		set.StringVar(&request.Name, "name", "", "")
		set.StringVar(&request.Source, "source", "", "")
		set.StringVar(&request.Destination, "destination", "", "")
		set.StringVar(&request.IdempotencyKey, "idempotency-key", "", "")
		set.StringVar(&request.ProofPath, "proof", "", "")
		var entries repeatedOption
		set.Var(&entries, "entry", "")
		err = set.Parse(args[1:])
		if err == nil && set.NArg() != 0 {
			err = errors.New("unexpected workflow arguments")
		}
		request.Entries = entries
		method = http.MethodPost
		path = "/api/v1/workflows"
		body = request
	case "status":
		if exact(1) {
			path = "/api/v1/overview"
		}
	case "api":
		if exact(1) {
			path = "/api/v1"
		}
	case "resources":
		if exact(1) {
			path = "/api/v1/runtime?view=resources"
		}
	case "bandwidth":
		if exact(3) {
			method = http.MethodPost
			path = "/api/v1/runtime/bandwidth"
			body = map[string]string{"id": args[1], "bandwidth": args[2]}
		}
	case "jobs":
		if len(args) == 1 || (len(args) == 2 && args[1] == "list") {
			path = "/api/v1/jobs"
			break
		}
		if len(args) >= 2 && (args[1] == "add" || args[1] == "preview") {
			request, idempotency, parseErr := parseJobCLI(args[2:])
			err = parseErr
			method = http.MethodPost
			path = "/api/v1/jobs"
			if args[1] == "preview" {
				path += "/preview"
			}
			body = request
			key = idempotency
			break
		}
		if len(args) == 5 && args[1] == "edit" && args[3] == "--file" {
			var request core.JobUpdateRequest
			err = readCommandFile(args[4], &request)
			body = request
			method, path = http.MethodPut, "/api/v1/jobs/"+url.PathEscape(args[2])
			break
		}
		if !exact(3) {
			break
		}
		switch args[1] {
		case "show", "wait":
			path = "/api/v1/jobs/" + url.PathEscape(args[2])
		case "log":
			path = "/api/v1/jobs/log?id=" + url.QueryEscape(args[2])
		case "retry", "cancel", "delete", "pause":
			method = http.MethodPost
			path = "/api/v1/jobs/action"
			body = map[string]string{"id": args[2], "action": args[1]}
		case "up", "down":
			method = http.MethodPost
			path = "/api/v1/jobs/action"
			delta := -1
			if args[1] == "down" {
				delta = 1
			}
			body = map[string]any{"id": args[2], "action": "move", "delta": delta}
		default:
			err = errors.New("jobs accepts list, show, wait, add, preview, edit, pause, retry, cancel, delete, up, down or log")
		}
	case "mounts":
		if len(args) == 2 && args[1] == "targets" {
			path = "/api/v1/mounts/targets"
			break
		}
		if len(args) == 1 || (len(args) == 2 && args[1] == "list") {
			path = "/api/v1/mounts"
			break
		}
		if !exact(3) {
			break
		}
		if args[1] != "start" && args[1] != "stop" {
			err = errors.New("mounts accepts list, start or stop")
			break
		}
		method = http.MethodPost
		path = "/api/v1/mounts/" + args[1]
		body = map[string]string{"id": args[2]}
	case "files":
		if len(args) == 3 && args[1] == "preview" {
			path = "/api/v1/files/preview?path=" + url.QueryEscape(args[2])
			break
		}
		if len(args) != 4 || args[2] != "--file" || (args[1] != "mkdir" && args[1] != "rename" && args[1] != "delete") {
			err = errors.New("files accepts preview <path> or mkdir|rename|delete --file <JSON>")
			break
		}
		var request core.FileActionRequest
		err = readCommandFile(args[3], &request)
		if err == nil && request.Operation != "" && request.Operation != args[1] {
			err = errors.New("file operation differs from command")
			break
		}
		request.Operation = args[1]
		method, path, body = http.MethodPost, "/api/v1/files/actions", request
	case "remotes":
		if len(args) == 1 || (len(args) == 2 && args[1] == "list") {
			path = "/api/v1/remotes"
			break
		}
		if !exact(3) {
			break
		}
		if args[1] != "reconnect" {
			err = errors.New("remotes accepts list or reconnect")
			break
		}
		method = http.MethodPost
		path = "/api/v1/remotes/reconnect"
		body = map[string]string{"name": args[2]}
	case "queue":
		if !exact(2) {
			break
		}
		if args[1] != "pause" && args[1] != "resume" && args[1] != "recover" {
			err = errors.New("queue accepts pause, resume or recover")
			break
		}
		method = http.MethodPost
		if args[1] == "recover" {
			path, body = "/api/v1/queue/recover", map[string]string{}
			break
		}
		path = "/api/v1/queue/pause"
		body = map[string]bool{"paused": args[1] == "pause"}
	case "theme":
		path = "/api/v1/settings"
		if len(args) == 1 {
			break
		}
		if !exact(2) {
			break
		}
		if !core.ValidAppearance(args[1]) {
			err = errors.New("theme accepts light, dark or system")
			break
		}
		method = http.MethodPut
		body = map[string]string{"appearance": args[1]}
	default:
		err = fmt.Errorf("unknown command %q; use --help", args[0])
	}
	return
}

type repeatedOption []string

func (r *repeatedOption) String() string         { return strings.Join(*r, ",") }
func (r *repeatedOption) Set(value string) error { *r = append(*r, value); return nil }

func parseJobCLI(args []string) (core.JobCreateRequest, string, error) {
	request := core.JobCreateRequest{}
	set := flag.NewFlagSet("jobs add", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	file := set.String("file", "", "")
	key := set.String("idempotency-key", "", "")
	set.StringVar(&request.Name, "name", "", "")
	set.StringVar(&request.Operation, "operation", "copy", "")
	set.StringVar(&request.Source, "source", "", "")
	set.StringVar(&request.Destination, "destination", "", "")
	set.IntVar(&request.Transfers, "transfers", 0, "")
	set.IntVar(&request.Checkers, "checkers", 0, "")
	set.StringVar(&request.Bandwidth, "bandwidth", "", "")
	set.BoolVar(&request.Checksum, "checksum", false, "")
	set.BoolVar(&request.AllowDelete, "allow-delete", false, "")
	set.BoolVar(&request.DryRun, "dry-run", false, "")
	set.IntVar(&request.MaxDelete, "max-delete", 10, "")
	set.StringVar(&request.PreviewID, "preview-id", "", "")
	set.BoolVar(&request.Immutable, "immutable", false, "")
	set.StringVar(&request.ChunkSize, "chunk-size", "", "")
	set.StringVar(&request.BufferSize, "buffer-size", "", "")
	cpu := set.Int("cpu-parallelism", 0, "")
	set.BoolVar(&request.CreateDirs, "create-empty-dirs", false, "")
	at := set.String("at", "", "")
	var includes repeatedOption
	var excludes repeatedOption
	set.Var(&includes, "include", "")
	set.Var(&excludes, "exclude", "")
	if err := set.Parse(args); err != nil {
		return request, "", err
	}
	if set.NArg() != 0 {
		return request, "", errors.New("unexpected arguments to jobs add")
	}
	if *file != "" {
		conflict := false
		set.Visit(func(f *flag.Flag) {
			if f.Name != "file" && f.Name != "idempotency-key" {
				conflict = true
			}
		})
		if conflict {
			return request, "", errors.New("--file cannot be combined with task fields")
		}
		if err := readCommandFile(*file, &request); err != nil {
			return request, "", err
		}
	} else {
		request.Includes = includes
		request.Excludes = excludes
		set.Visit(func(f *flag.Flag) {
			if f.Name == "cpu-parallelism" {
				request.CPUParallelism = cpu
			}
		})
	}
	if request.Name == "" || request.Source == "" || request.Destination == "" {
		return request, "", errors.New("jobs add requires --name, --source and --destination")
	}
	if *at != "" {
		when, err := time.Parse(time.RFC3339, *at)
		if err != nil {
			return request, "", errors.New("--at requires an RFC3339 timestamp with timezone")
		}
		request.NotBefore = &when
	}
	return request, *key, nil
}

const maxCLIResponseBytes = 16 << 20

var cliHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     30 * time.Second,
	},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
}

func callAPI(ctx context.Context, base, method, path string, body any, key string) ([]byte, error) {
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-RcloneGo-Client", "1")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if err := authenticateCLIRequest(req); err != nil {
		return nil, err
	}
	resp, err := cliHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", base, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCLIResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxCLIResponseBytes {
		return nil, fmt.Errorf("API response exceeded %d bytes", maxCLIResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var failure APIError
		_ = json.Unmarshal(raw, &failure)
		failure.HTTPStatus = resp.StatusCode
		if failure.Message == "" {
			failure.Message = core.ValueOr(failure.LegacyError, resp.Status)
		}
		if failure.Code == "" {
			failure.Code = "http_error"
		}
		return nil, &failure
	}
	return raw, nil
}

func authenticateCLIRequest(req *http.Request) error {
	if explicit := os.Getenv("RCLONEGO_TOKEN_FILE"); explicit != "" {
		rawToken, err := os.ReadFile(explicit)
		if err != nil {
			return fmt.Errorf("read RCLONEGO_TOKEN_FILE: %w", err)
		}
		token := strings.TrimSpace(string(rawToken))
		if token == "" {
			return errors.New("RCLONEGO_TOKEN_FILE is empty")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	dir, err := session.DataDir()
	if err == nil {
		if rawToken, err := os.ReadFile(filepath.Join(dir, "api-token")); err == nil {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(rawToken)))
		}
	}
	return nil
}

func printCLIResult(out io.Writer, args []string, raw []byte) error {
	if args[0] == "browse" || args[0] == "usage" || args[0] == "tokens" || args[0] == "automations" {
		return printAgentResult(out, args, raw)
	}
	if args[0] == "workflows" || args[0] == "runs" || args[0] == "doctor" {
		return printExecution(out, args, raw)
	}
	w := tabwriter.NewWriter(out, 0, 4, 3, ' ', 0)
	switch args[0] {
	case "resources":
		var snapshot core.ResourceSnapshot
		if err := json.Unmarshal(raw, &snapshot); err != nil {
			return err
		}
		fmt.Fprintf(w, "采样时间\t%s\n逻辑核心\t%d\n客户端协程\t%d\n", snapshot.UpdatedAt.Local().Format("2006-01-02 15:04:05"), snapshot.LogicalCPUs, snapshot.Goroutines)
		fmt.Fprintln(w, "PID\t进程\tCPU\t私有提交内存\t系统线程\t归属")
		for _, p := range snapshot.Processes {
			cpu, memory := "—", "—"
			if p.CPUAvailable {
				cpu = fmt.Sprintf("%.1f%%", p.CPUPercent)
			}
			if p.MemoryAvailable {
				memory = formatBytes(p.MemoryBytes)
			}
			scope := "本客户端"
			if p.External {
				scope = "其他 rclone"
			}
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%d\t%s\n", p.PID, p.Name, cpu, memory, p.Threads, scope)
		}
	case "workflow":
		var jobs []core.Job
		if err := json.Unmarshal(raw, &jobs); err != nil {
			return err
		}
		fmt.Fprintf(w, "已创建工作流\t%d 个步骤\n", len(jobs))
		for _, job := range jobs {
			fmt.Fprintf(w, "%d/%d\t%s\t%s\t%s\n", job.WorkflowStep, job.WorkflowSize, job.ID, operationLabel(job.Operation), job.Name)
		}
	case "bandwidth":
		fmt.Fprintf(w, "运行限速\t%s\n", args[2])
	case "status":
		var state struct {
			Version     string              `json:"version"`
			Activity    core.ActivityStatus `json:"activity"`
			Paused      bool                `json:"queue_paused"`
			Jobs        []core.Job          `json:"jobs"`
			RemoteCount int                 `json:"remote_count"`
		}
		if err := json.Unmarshal(raw, &state); err != nil {
			return err
		}
		fmt.Fprintf(w, "rclone\t%s\n云端账户\t%d\n队列\t%s · %d 个任务\n", state.Version, state.RemoteCount, map[bool]string{true: "已暂停", false: "就绪"}[state.Paused], len(state.Jobs))
		if state.Activity.Available && state.Activity.Stats != nil {
			s := state.Activity.Stats
			pct := progressValue(s.Bytes, s.TotalBytes)
			if pct >= 0 {
				fmt.Fprintf(w, "当前阶段\t%s / %s · %.1f%%\n", formatBytes(s.Bytes), formatBytes(s.TotalBytes), pct*100)
			}
			fmt.Fprintf(w, "上传速度\t%.2f MiB/s\n活动文件\t%d\n已传文件\t%d / %d\n错误\t%d\n", s.Speed/1024/1024, len(s.Transferring), s.Transfers, s.TotalTransfers, s.Errors)
			if len(s.Transferring) > 0 {
				fmt.Fprintf(w, "目标\t%s\n", s.Transferring[0].DstFs)
			}
		} else {
			fmt.Fprintln(w, "上传器\t未连接")
		}
	case "jobs":
		if len(args) > 1 && args[1] == "preview" {
			var preview core.Preview
			if err := json.Unmarshal(raw, &preview); err != nil {
				return err
			}
			fmt.Fprintf(out, "预览 ID: %s\n有效期: %s\n源: %s\n目标: %s\n范围: %s\n",
				preview.ID, preview.ExpiresAt.Local().Format(time.RFC3339), preview.Source, preview.Destination, preview.Scope)
			fmt.Fprintf(out, "新增 %d · 修改 %d · 删除 %d · 目标额外文件 %d · 无变化 %d\n",
				preview.Summary.Added, preview.Summary.Changed, preview.Summary.Deleted,
				preview.Summary.DestinationOnly, preview.Summary.Unchanged)
			actionLabels := map[string]string{"added": "新增", "changed": "修改", "deleted": "删除", "destination_only": "目标额外文件", "error": "比较错误"}
			for _, entry := range preview.Entries {
				fmt.Fprintf(out, "  %s  %s\n", core.ValueOr(actionLabels[entry.Action], entry.Action), entry.Path)
			}
			if preview.EntriesTruncated {
				fmt.Fprintln(out, "仅显示部分明细；请同时检查报告完整性")
			}
			if preview.ReportIncomplete {
				fmt.Fprintln(out, "比较报告不完整，请修正后重新预览")
			}
			if len(preview.Entries) == 0 && preview.Log != "" {
				fmt.Fprintln(out, preview.Log)
			}
			return nil
		}
		if len(args) == 3 && args[1] == "log" {
			var result struct {
				Log string `json:"log"`
			}
			if err := json.Unmarshal(raw, &result); err != nil {
				return err
			}
			fmt.Fprint(out, result.Log)
			return nil
		}
		if len(args) == 3 && args[1] == "show" {
			var job core.Job
			if err := json.Unmarshal(raw, &job); err != nil {
				return err
			}
			fmt.Fprintf(w, "ID\t%s\n任务\t%s\n状态\t%s\n源\t%s\n目标\t%s\n", job.ID, job.Name, statusLabel(job.Status), job.Source, job.Destination)
			fmt.Fprintf(w, "并发\t%d 传输 / %d 校验\n缓冲\t%s\n分块\t%s\nCPU 并行度\t%d\n", job.Transfers, job.Checkers, job.BufferSize, job.ChunkSize, job.CPUParallelism)
			fmt.Fprintf(w, "字节\t%s / %s\n文件\t%d / %d\n校验\t%d / %d\n", formatBytes(job.Bytes), formatBytes(job.TotalBytes), job.FilesDone, job.FilesTotal, job.ChecksDone, job.ChecksTotal)
			if job.Error != "" {
				fmt.Fprintf(w, "错误\t%s\n", job.Error)
			}
			return w.Flush()
		}
		if len(args) == 1 || (len(args) == 2 && args[1] == "list") {
			var result struct {
				Jobs []core.Job `json:"jobs"`
			}
			if err := json.Unmarshal(raw, &result); err != nil {
				return err
			}
			fmt.Fprintln(w, "顺序\tID\t任务\t状态\t操作\t已传")
			sort.Slice(result.Jobs, func(i, j int) bool { return result.Jobs[i].Position < result.Jobs[j].Position })
			for _, job := range result.Jobs {
				fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", job.Position, job.ID, job.Name, statusLabel(job.Status), operationLabel(job.Operation), formatBytes(job.Bytes))
			}
		} else {
			var job core.Job
			_ = json.Unmarshal(raw, &job)
			if job.ID != "" {
				fmt.Fprintf(w, "已创建\t%s\t%s\n", job.ID, job.Name)
			} else {
				fmt.Fprintln(w, "任务操作完成")
			}
		}
	case "mounts":
		if len(args) <= 2 {
			var mounts []core.MountView
			if err := json.Unmarshal(raw, &mounts); err != nil {
				return err
			}
			fmt.Fprintln(w, "ID\t盘符\t名称\t远端\t状态")
			for _, m := range mounts {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", m.ID, m.Drive, m.Name, m.Remote, map[bool]string{true: "已挂载", false: "未挂载"}[m.Running])
			}
		} else {
			fmt.Fprintln(w, "映射操作完成")
		}
	case "remotes":
		if len(args) <= 2 {
			var remotes []core.RemoteInfo
			if err := json.Unmarshal(raw, &remotes); err != nil {
				return err
			}
			fmt.Fprintln(w, "名称\t类型")
			for _, r := range remotes {
				fmt.Fprintf(w, "%s\t%s\n", r.Name, r.Type)
			}
		} else {
			var account core.AccountView
			if err := json.Unmarshal(raw, &account); err != nil {
				return err
			}
			fmt.Fprintf(w, "账户配置会话\t%s\n状态\t%s\n", account.ID, account.Status)
		}
	case "theme":
		var result struct {
			Appearance string `json:"appearance"`
		}
		if err := json.Unmarshal(raw, &result); err != nil {
			return err
		}
		fmt.Fprintf(w, "外观\t%s\n", result.Appearance)
	case "queue":
		if args[1] == "recover" {
			var health core.ServiceHealth
			if err := json.Unmarshal(raw, &health); err != nil {
				return err
			}
			fmt.Fprintf(w, "队列\t%s\n状态\t%s\n", health.Code, health.Message)
			break
		}
		fmt.Fprintln(w, "队列已"+map[string]string{"pause": "暂停", "resume": "继续"}[args[1]])
	default:
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			return err
		}
		fmt.Fprintln(w, pretty.String())
	}
	return w.Flush()
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func cliError(out io.Writer, structured bool, err error) int {
	if structured {
		var failure *APIError
		if errors.As(err, &failure) {
			_ = json.NewEncoder(out).Encode(failure)
		} else {
			code := "client_error"
			if errors.Is(err, context.DeadlineExceeded) {
				code = "timeout"
			}
			if errors.Is(err, context.Canceled) {
				code = "cancelled"
			}
			_ = json.NewEncoder(out).Encode(map[string]any{"ok": false, "error": err.Error(), "message": err.Error(), "code": code, "retryable": code == "timeout"})
		}
	} else {
		fmt.Fprintln(out, "错误：", err)
	}
	return 1
}

type APIError struct {
	HTTPStatus  int    `json:"http_status"`
	Code        string `json:"code"`
	Message     string `json:"message"`
	Retryable   bool   `json:"retryable"`
	NextAction  string `json:"next_action,omitempty"`
	LegacyError string `json:"error"`
}

func (e *APIError) Error() string { return fmt.Sprintf("%d %s: %s", e.HTTPStatus, e.Code, e.Message) }

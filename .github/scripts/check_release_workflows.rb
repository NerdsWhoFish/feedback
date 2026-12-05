require "open3"
require "tempfile"
require "yaml"

TRUSTED_DISPATCH = "needs.authorize.outputs.allowed == 'true'".freeze
WORKFLOWS = File.expand_path("../workflows", __dir__)

def triggers(workflow)
  # Psych can read the unquoted YAML key "on" as the boolean true.
  events = workflow.fetch("on") { workflow.fetch(true) }
  events.is_a?(Hash) ? events.keys : Array(events)
end

def permissions(workflow, job)
  job.fetch("permissions") { workflow.fetch("permissions", {}) }
end

def publishes?(permissions)
  permissions == "write-all" ||
    (permissions.is_a?(Hash) && %w[contents packages].any? { |scope| permissions[scope] == "write" })
end

def unguarded_jobs(workflow)
  return [] unless triggers(workflow).include?("workflow_dispatch")

  jobs = workflow.fetch("jobs")
  publishing = jobs.select { |_, job| publishes?(permissions(workflow, job)) }
  return [] if publishing.empty?
  return publishing.keys unless exact_dispatch_gate?(workflow, jobs.fetch("authorize", {}))

  publishing.filter_map do |name, job|
    guard = job["if"].to_s.strip.sub(/\A\$\{\{\s*(.*?)\s*\}\}\z/, '\1')
    name unless job["needs"] == "authorize" && guard == TRUSTED_DISPATCH
  end
end

def exact_dispatch_gate?(workflow, gate)
  return false unless permissions(workflow, gate) == {} &&
                      gate.dig("outputs", "allowed") == '${{ steps.check.outputs.allowed }}'

  steps = gate.fetch("steps", [])
  return false unless steps.length == 1

  check = steps.first
  return false unless check.values_at("id", "shell") == %w[check bash] && check.key?("run")

  # Run the actual prerequisite with runner-provided variables and a temporary output file.
  [
    ["workflow_dispatch", "refs/heads/main", "allowed=true\n"],
    ["workflow_dispatch", "refs/heads/Main", ""],
    ["workflow_dispatch", "refs/heads/topic", ""],
    ["workflow_dispatch", "refs/tags/main", ""],
    ["push", "refs/heads/main", ""],
    ["pull_request", "refs/pull/1/merge", ""],
  ].each do |event, ref, expected|
    Tempfile.create("release-authorization") do |output|
      env = { "GITHUB_EVENT_NAME" => event, "GITHUB_REF" => ref, "GITHUB_OUTPUT" => output.path }
      _, stderr, status = Open3.capture3(env, "bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", check.fetch("run"))
      abort "Release authorization failed for #{event} on #{ref}: #{stderr}" unless status.success?
      abort "Unexpected release eligibility for #{event} on #{ref}" unless output.read == expected
    end
  end
  true
end

unguarded_fixture = <<~YAML
  on:
    workflow_dispatch:
  permissions:
    contents: read
  jobs:
    release:
      if: github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main'
      runs-on: ubuntu-latest
      permissions:
        contents: write
        packages: write
YAML
abort "A release guarded by Actions ref equality must fail policy" unless unguarded_jobs(YAML.safe_load(unguarded_fixture)) == ["release"]

Dir.glob(File.join(WORKFLOWS, "*.{yml,yaml}")).sort.each do |path|
  unguarded_jobs(YAML.safe_load_file(path)).each do |job|
    abort "#{path}: job #{job} requires the exact-ref authorize job and its trusted dispatch guard"
  end
end

dry_run = YAML.safe_load_file(File.join(WORKFLOWS, "release-dry-run.yaml"))
snapshot = dry_run.fetch("jobs").fetch("snapshot")
quill = snapshot.fetch("steps").find { |step| step.fetch("uses", "").start_with?("NerdsWhoFish/quill@") }
unless triggers(dry_run).include?("pull_request") && !snapshot.key?("if") &&
       dry_run.fetch("jobs").values.all? { |job| permissions(dry_run, job) == { "contents" => "read" } } &&
       quill && quill.fetch("with").values_at("dry-run", "docker-login") == %w[true false]
  abort "Pull requests must retain the separate read-only release dry run"
end

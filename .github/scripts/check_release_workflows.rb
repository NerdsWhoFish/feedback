require "yaml"

TRUSTED_DISPATCH = "github.event_name == 'workflow_dispatch' && github.ref == 'refs/heads/main'".freeze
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

  workflow.fetch("jobs").filter_map do |name, job|
    guard = job["if"].to_s.strip.sub(/\A\$\{\{\s*(.*?)\s*\}\}\z/, '\1')
    name if publishes?(permissions(workflow, job)) && guard != TRUSTED_DISPATCH
  end
end

unguarded_fixture = <<~YAML
  on:
    workflow_dispatch:
  permissions:
    contents: read
  jobs:
    release:
      runs-on: ubuntu-latest
      permissions:
        contents: write
        packages: write
YAML
guarded_fixture = unguarded_fixture.sub("  release:\n", "  release:\n    if: #{TRUSTED_DISPATCH}\n")
guarded_workflow = YAML.safe_load(guarded_fixture)
abort "The unguarded release fixture must fail policy" unless unguarded_jobs(YAML.safe_load(unguarded_fixture)) == ["release"]
abort "The guarded release fixture must pass policy" unless unguarded_jobs(guarded_workflow).empty?

# The policy admits only this conjunction of equality tests. Check its two
# clauses against static GitHub contexts without running a release workflow.
guard_clauses = guarded_workflow.fetch("jobs").fetch("release").fetch("if").split(" && ")
[
  ["workflow_dispatch", "refs/heads/main", true],
  ["workflow_dispatch", "refs/heads/topic", false],
  ["workflow_dispatch", "refs/tags/v1.0.0", false],
  ["push", "refs/heads/main", false],
  ["pull_request", "refs/pull/1/merge", false],
].each do |event, ref, expected|
  context = { "github.event_name" => event, "github.ref" => ref }
  eligible = guard_clauses.all? do |clause|
    field, value = clause.split(" == ", 2)
    context.fetch(field) == value.delete_prefix("'").delete_suffix("'")
  end
  abort "Unexpected release eligibility for #{event} on #{ref}" unless eligible == expected
end

Dir.glob(File.join(WORKFLOWS, "*.{yml,yaml}")).sort.each do |path|
  unguarded_jobs(YAML.safe_load_file(path)).each do |job|
    abort "#{path}: job #{job} requires the trusted dispatch guard: #{TRUSTED_DISPATCH}"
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

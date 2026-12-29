# Workflows

This page contains practical recipes for common tasks.

## Generate repositories

For all students/groups in assignment:

```sh
glabs generate <course> <assignment>
```

For selected students/groups using regex patterns:

```sh
glabs generate <course> <assignment> alice bob 'a.*'
```

## Protect branches for existing repositories

```sh
glabs protect <course> <assignment>
```

Use this after changing branch protection settings in config. Does not regenerate repositories, only updates protection rules.

## Merge-only development branch

Use this branch config:

```yaml
branches:
  - name: main
    mergeOnly: true
    default: true
```

Expected behavior in GitLab UI:

- **Allowed to merge**: Developers and Maintainers
- **Allowed to push and merge**: No one

This allows developers to review and merge code, but cannot push directly.

## Clone repositories locally

```sh
glabs clone <course> <assignment>
```

**Useful flags:**

- `-b, --branch`: checkout specific branch
- `-p, --path`: target directory
- `-f, --force`: remove existing directory first
- `-s, --suppress`: print only local paths (for scripting)

**Examples:**

Clone to specific directory:

```sh
glabs clone mpd blatt01 -p ~/work/submissions
```

Clone and force-remove existing:

```sh
glabs clone mpd blatt01 -f -p /tmp/work
```

Clone only students matching pattern:

```sh
glabs clone mpd blatt01 'a.*' -p /tmp/work
```

## Get repository URLs

```sh
glabs urls <course> <assignment>
```

**Open pages directly in browser:**

```sh
glabs urls <course> <assignment> | xargs open
```

**Save to file:**

```sh
glabs urls <course> <assignment> > urls.txt
```

## Change project access level

Change the access level for existing repositories:

```sh
glabs setaccess <course> <assignment> -l developer
```

**Supported levels:**

- `guest` (10): can view projects
- `reporter` (20): can create issues, pull requests
- `developer` (30): can push code, merge
- `maintainer` (40): full admin access

**Override per assignment:**

```sh
glabs setaccess mpd blatt01 -l reporter
```

Only affect specific students:

```sh
glabs setaccess mpd blatt01 alice bob -l maintainer
```

## Delete repositories permanently

```sh
glabs delete <course> <assignment>
```

⚠️ **Warning**: This asks for confirmation and permanently deletes all repositories. Cannot be undone.

Delete only specific student repos:

```sh
glabs delete mpd blatt01 alice
```

## Update repositories with new code

```sh
glabs update <course> <assignment>
```

⚠️ **USE WITH CARE!** Only works with unmodified repositories. Merge conflicts cannot be resolved automatically.

**When to use:**

- Early in the semester, before students start working
- To push bug fixes to starter code
- Small template changes across all repos

**When NOT to use:**

- After students have worked on code
- If you're unsure about merge conflicts
- In production/live semester

## Archive or unarchive repositories

**Archive (hide from UI):**

```sh
glabs archive <course> <assignment>
```

**Unarchive:**

```sh
glabs archive <course> <assignment> -u
```

Archived projects are hidden in GitLab UI but:
- Data is still there
- Can be unarchived anytime
- Useful for cleanup at semester end

## Generate reports

**Default (plain text):**

```sh
glabs report <course> <assignment>
```

**HTML report:**

```sh
glabs report <course> <assignment> --html
```

**JSON report (for scripts):**

```sh
glabs report <course> <assignment> --json
```

**Custom template:**

1. Export default template:

```sh
glabs report <course> <assignment> -e > template.tmpl
```

2. Modify the template

3. Use custom template:

```sh
glabs report <course> <assignment> --html -t template.tmpl
```

## Release workflow with merge requests and Docker

Use this config for release setup:

```yaml
release:
  mergeRequest:
    source: develop      # Branch with new code
    target: main         # Production branch
    pipeline: true       # Wait for CI/CD to pass
  dockerImages:
    - myapp/backend
    - myapp/frontend
```

When configured, glabs can manage:

- Automatic merge request creation
- Docker image builds
- Container registry integration

This enables a GitLab Flow where development happens on `develop` and production releases are merged to `main`.

## Replicate issues from starter repository

When creating new repositories from startercode, configure issue replication with `issues`:

```yaml
issues:
  replicateFromStartercode: true
  issueNumbers: [1, 3, 7]
```

**Behavior:**

- Only on newly generated repositories — for later issues see below
- Copies title, description, labels, assignees (where possible) and state from starter repo
- Creates new issues in student repos
- Useful for: assignment requirements, bonus tasks, grading checklist

**Examples:**

```yaml
startercode:
  url: git@gitlab.example.org:course/starter.git
issues:
  replicateFromStartercode: true
  issueNumbers: [1]  # Replicate first issue (usually assignment spec)
```

### Hand out milestones later

For a project that runs over the whole semester with one issue per milestone, give the
repositories only the first issue at `generate` and copy each further one when it is due:

```yaml
issues:
  replicateFromStartercode: true
  issueNumbers: [1]   # milestones 2..6 follow with `glabs issue`
```

```sh
glabs generate course projekt
# weeks later, per milestone:
glabs issue --status course projekt             # who has what
glabs issue course projekt 2 --dry-run
glabs issue course projekt 2 --due 2027-05-14
```

Running it twice is harmless: repositories that already have the issue are reported and
skipped. Groups added later get everything they miss by running each number again — only
they receive a copy.

## Seed repositories with custom code

For complex seeding (beyond simple startercode copy), use seeder:

```yaml
seeder:
  cmd: python
  args:
    - /path/to/generator.py
    - "%s"              # %s is replaced with repo path
  name: Generator Bot
  email: generator@example.org
  toBranch: main
  protectToBranch: false
```

**The seeder script receives the local path and can:**

- Generate files programmatically
- Create specific folder structures
- Run build commands
- Commit with custom author/email

**With GPG signing:**

```yaml
seeder:
  cmd: python
  args: [/path/to/gen.py, "%s"]
  name: Bot Name
  email: bot@example.org
  signKey: |
    -----BEGIN PGP PRIVATE KEY BLOCK-----
    [base64-encoded key]
    -----END PGP PRIVATE KEY BLOCK-----
```

When you run `generate`, you will be prompted for the GPG passphrase if needed.

## Enable Dependency-Proxy for students

GitLab's Dependency-Proxy allows students to pull container images through your GitLab instance
without direct access to Docker Hub or other registries. This requires students to have at least
**guest** access to the course subgroup.

**Setup:**

1. Add students to your course configuration:

```yaml
vss:
  coursepath: vss/semester
  semesterpath: ob-26ss

  students:
    - alice@example.org
    - bob@example.org

  groups:
    grp01:
      - alice@example.org
    grp02:
      - bob@example.org
```

2. Add all students as guests to the course subgroup:

```sh
glabs addgroupguests vss
```

This adds all students and group members with **guest** permissions to `vss/semester/ob-26ss`.

**Verify in GitLab:**

- Navigate to `vss/semester/ob-26ss` subgroup
- Check **Members** tab
- Students should appear with **Guest** access level

**Using Dependency-Proxy in Dockerfiles:**

Students can now use the proxy in their Dockerfiles:

```dockerfile
# Instead of:
# FROM node:20

# Use:
FROM ${CI_DEPENDENCY_PROXY_DIRECT_GROUP_IMAGE_PREFIX}/library/node:20
```

**Notes:**

- Guest access is sufficient for Dependency-Proxy
- Access level is set to **guest** (principle of least privilege)
- Newly created memberships/invitations expire automatically after 1 year
- Only affects the course subgroup, not individual assignment repositories
- Run after course config is finalized, before students start using containers

## Show resolved configuration

Debug what glabs actually uses:

```sh
glabs show <course> <assignment>
```

This shows the merged configuration after:
- Loading main config (~/.glabs.yaml)
- Loading course config
- Loading assignment config
- Applying defaults

Useful for understanding which values are being used.

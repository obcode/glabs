# Configuration Reference

glabs uses two configuration layers:

1. **Main config** (global, ~/.glabs.yaml)
2. **Course configs** (per course and assignment)

Configuration is merged from top to bottom: main config → course config → assignment overrides → defaults.

If you are migrating from the previous startercode structure, use [migration.md](migration.md).

## Main config

Default file: ~/.glabs with any Viper-supported extension (for example .yaml, .yml, .json)

```yaml
gitlab:
  host: https://gitlab.example.org
  token: <personal-access-token>

coursesfilepath: /absolute/path/to/course-configs
courses:
  - mpd
  - vss
```

### Keys

| Key | Purpose | Required | Default |
|---|---|---|---|
| `gitlab.host` | Base URL of your GitLab instance | Yes | — |
| `gitlab.token` | Personal access token, scopes `api` and `write_repository` | Yes | — |
| `coursesfilepath` | Directory containing course config files | Yes | — |
| `courses` | List of course file basenames to load | Yes | — |

### Notes

- **gitlab.token**: used for both the API and git. It needs `write_repository` in
  addition to `api`, because glabs pushes over HTTPS. Since glabs v3 there is no
  separate SSH key.
- **coursesfilepath**: Must be absolute path
- **courses**: Filenames without extension (glabs adds .yaml/.yml/etc)

## Course configuration

Create course files in `coursesfilepath`, for example `mpd.yaml`:

```yaml
mpd:
  coursepath: mpd/semester          # GitLab subgroup path
  semesterpath: ob-26ss             # Optional semester identifier
  useCoursenameAsPrefix: false      # Add course name to project names
  useEmailDomainAsSuffix: true      # Add domainname to repo name

  students:
    - alice@example.org
    - bob.student@university.edu

  groups:
    team-a:
      - alice@example.org
      - charlie@example.org
    team-b:
      - bob.student@university.edu

  blatt01:
    assignmentpath: blatt-01
    description: Assignment 1
    per: student
    accesslevel: developer
    startercode: ...

  blatt02:
    # Overrides
    students:
      - alice@example.org
```

### Course-level keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `coursepath` | GitLab subgroup path for course | — | Required |
| `semesterpath` | Additional grouping level | — | Optional |
| `useCoursenameAsPrefix` | Prepend course name to project names | `false` | Example: `mpd-blatt01` |
| `useEmailDomainAsSuffix` | Use full email (with `_at_...`) as repo suffix | `true` | If `false`, only the part before `@` is used (e.g. `alice` instead of `alice_at_example.org`). |
| `students` | List of course-wide students | — | Can be overridden per assignment |
| `groups` | Dict of group → student lists | — | For `per: group` assignments |

### Student/Group specification

Students and groups can be specified by:

- **Email**: `alice@example.org`
- **Username**: `alice`
- **User ID**: `12345`


You can mix formats. By default, if using emails, the `@` is replaced with `_at_` in project names (filesystem compatibility), e.g. `mpd-blatt01-alice_at_example.org`.
If you set `useEmailDomainAsSuffix: false`, only the part before the `@` is used, e.g. `mpd-blatt01-alice`.

When GitLab creates a repository it derives the project **path** from the name. If the name is already a valid path (letters, digits, `_`, `-`, `.`) it is kept as-is — so `mpd-blatt01-alice_at_example.org` keeps its dot and case. If the name contains any other character (for example `+` or a space), GitLab slugifies the **whole** name instead: every run of invalid characters becomes a single `-`, dots also turn into `-`, and the result is lowercased. glabs mirrors this so the printed URL and the path used to find a project match the repository GitLab actually creates — e.g. a name `…fabian+gitinvited_at_hm.edu` is stored at the path `…fabian-gitinvited_at_hm-edu`.

The `coursepath`, `semesterpath` and `assignmentpath` segments form the **group** hierarchy and follow GitLab's group-path rules, which differ from project paths in one way: group paths are always **lowercased** (the web UI derives a lowercase path from the group name). glabs normalizes each segment individually — slugifying invalid characters while preserving the `/` separators — and lowercases the result, so a `semesterpath: SS2024` resolves to the subgroup `ss2024` that GitLab actually creates. Without this, glabs would search for the verbatim `SS2024` path, fail to find it, and ask you to create the subgroup manually.

### Student/Group filtering

When running commands, you can filter:

```sh
# Filter by regex pattern
glabs generate mpd blatt01 'a.*'

# Multiple patterns
glabs generate mpd blatt01 alice bob
```

Patterns are **regular expressions**, so:
- `alice` matches exactly "alice"
- `a.*` matches "alice", "bob" (any name with 'a')
- `^a` matches names starting with 'a'

## Assignment-level configuration

```yaml
<course>:
  <assignment>:
    assignmentpath: blatt-01
    description: Assignment 1
    per: student
    accesslevel: developer
    containerRegistry: false
    mergeRequest:
      mergeMethod: merge        # merge | semi_linear | ff
      squashOption: default_off  # never | always | default_off | default_on

    startercode:
      ...
    seeder:
      ...
    clone:
      ...
    release:
      ...
```

### Assignment-level keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `assignmentpath` | GitLab path segment for repos | — | Required |
| `per` | `student` or `group` | `student` | Determines repo naming and access |
| `description` | GitLab project description | `generated by glabs` | Visible in UI |
| `accesslevel` | Initial project access (see below) | `developer` | Can be changed later with `setaccess` |
| `containerRegistry` | Enable container registry | `false` | Auto-enabled if `release.dockerImages` set |
| `students` | Override/add assignment-specific students | — | Merged with course-level |
| `groups` | Override/add assignment-specific groups | — | Merged with course-level |
| `extends` | Inherit configuration from another assignment | — | See [Inheritance](#assignment-inheritance) |

### Assignment inheritance

Assignments are often nearly identical from one to the next. Instead of
copy-pasting the whole block, an assignment can inherit from another assignment
in the same course with `extends` and override only what differs — much like
subclassing in OOP.

```yaml
blatt09:
  assignmentpath: blatt-09
  description: Blatt 9
  per: student
  mergeRequest:
    mergeMethod: semi_linear
    squashOption: never
    pipeline: true
  startercode:
    url: git@gitlab.lrz.de:mpd/labs/blatt-09.git
    fromBranch: startercode
    template: true
  branches:
    - name: main
      mergeOnly: true
  deferredBranches:
    devcontainer:
      url: git@gitlab.lrz.de:mpd/devcontainer.git
      fromBranch: main
      toBranch: devcontainer
    solution:
      fromBranch: solution
      orphanMessage: "Lösungsvorschlag [skip ci]"

blatt10:
  extends: blatt09          # inherit everything from blatt09 ...
  assignmentpath: blatt-10  # ... and override only what differs
  description: Blatt 10
  startercode:
    url: git@gitlab.lrz.de:mpd/labs/blatt-10.git   # other startercode fields are inherited
```

Merge semantics (the child always wins):

- **Maps** (`mergeRequest`, `startercode`, `deferredBranches`, …) are
  **deep-merged**. In the example above, `blatt10` only sets `startercode.url`;
  `fromBranch` and `template` are inherited from `blatt09`. The same applies per
  nested deferred branch — overriding `solution.orphanMessage` keeps the rest of
  `solution` and the whole `devcontainer` entry.
- **Scalars and lists** (`description`, `branches`, `issues.issueNumbers`, …)
  are **replaced wholesale**. To change one entry of a list you must restate the
  full list.

Notes:

- `extends` refers to another assignment **in the same course** by its key name.
- Inheritance chains are allowed (`blatt11` → `blatt10` → `blatt09`); values are
  resolved transitively. Cycles and missing parents are reported as errors.

#### Abstract base assignments

A common pattern is a base entry that holds shared configuration and is only ever
inherited from, never generated. Mark it with `abstract: true` — much like an
abstract class. Any command targeting it directly (`generate`, `protect`,
`clone`, …) is rejected with an error.

```yaml
defaults:
  abstract: true          # base only — `glabs generate mpd defaults` is refused
  per: student
  mergeRequest:
    mergeMethod: semi_linear
    squashOption: never
    pipeline: true
  branches:
    - name: main
      mergeOnly: true

blatt01:
  extends: defaults       # inherits everything above
  assignmentpath: blatt-01
  description: Blatt 1
  startercode:
    url: git@gitlab.lrz.de:mpd/startercode/blatt-01.git
    fromBranch: template
```

The `abstract` flag is **not inherited**: `blatt01` above stays a normal,
generatable assignment.

### Access level values

| Level | Value | Permissions |
|---|---|---|
| **guest** | 10 | View public projects, comment on issues |
| **reporter** | 20 | Create issues, cannot push code |
| **developer** | 30 | Push code, merge pull requests (default) |
| **maintainer** | 40 | Full admin access including settings |

**Example:**

```yaml
blatt01:
  accesslevel: reporter  # Students can only view and comment
```

Change after creation:

```sh
glabs setaccess mpd blatt01 -l maintainer
```

## Startercode options

Clone from a starter repository to each student repo:

```yaml
startercode:
  url: git@gitlab.example.org:mpd/startercode/blatt-01.git
  fromBranch: template       # Clone this branch
  # tag: startercode         # Optional: create this tag in generated repos at startercode commit
  toBranch: main             # Into this branch
  additionalBranches: []     # Push starter/<branch> to repo/<branch>
```

### Startercode keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `url` | SSH URL of starter repo | — | Required if startercode block exists |
| `fromBranch` | Source branch in starter | `main` | Must exist in starter repo |
| `tag` | Tag created in generated repos | empty | Marks the pushed startercode commit in each target repo |
| `toBranch` | Target branch in new repos | `main` | Usually production branch |
| `additionalBranches` | Additional branches mirrored from starter repo | `[]` | Each `x` maps `starter/x -> repo/x` |

Important behavior:

- Only branches listed in `startercode.additionalBranches` are mirrored from starter with branch-specific content.
- All other generated branches are created from the state of `startercode.toBranch`.
- This means that branches from the `branches:` block that are not in `additionalBranches` start identical to `toBranch`.

## Branch options

Define branch creation, protection and default branch independently from startercode:

```yaml
branches:
  - name: main
    protect: true
    allowForcePush: false
    default: false

  - name: develop
    mergeOnly: true
    codeOwnerApprovalRequired: true
    default: true

  - name: reference
    push: noOne    # nobody pushes, not even maintainers
    merge: noOne   # nobody merges either: the branch is read-only
```

### Branch keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `name` | Branch name | — | Required |
| `protect` | Maintainer-only push/merge | `false` | Same semantics as classic protected branch |
| `mergeOnly` | Developers may merge but cannot push | `false` | Sets push=`No one`, merge=`Developers` |
| `push` | Who may push: `noOne`, `developer`, `maintainer` | — | Protects the branch; overrides the push half of `protect`/`mergeOnly` |
| `merge` | Who may merge: `noOne`, `developer`, `maintainer` | — | Protects the branch; overrides the merge half of `protect`/`mergeOnly` |
| `default` | Set as project default branch | `false` | If none is set, first branch becomes default |
| `allowForcePush` | Allow force-push on protected branch | `false` | Passed through to GitLab protected branch settings |
| `codeOwnerApprovalRequired` | Require Code Owner approval | `false` | Passed through to GitLab protected branch settings |

### Branch protection notes

- `mergeOnly: true` takes precedence over `protect: true` for that branch
- `push` and `merge` take precedence over both shorthands, each for its own half. A half that neither sets stays at `maintainer`, GitLab's default. Examples:
  - only via merge request, nobody pushes, maintainers merge: `push: noOne`, `merge: maintainer`
  - fully locked: `push: noOne`, `merge: noOne`
- `developer` means "Developers + Maintainers", as in GitLab. Values are case-insensitive; anything else is a configuration error
- Maintainers can always unprotect a branch in GitLab. If students are maintainers of their repositories, branch protection guides them but does not lock them out
- Branches are created for generated projects based on this list
- Branch creation base is `startercode.toBranch` (or `seeder.toBranch` when seeder is used)
- If a branch name is also listed in `startercode.additionalBranches`, the mirrored starter branch content is used for that branch
- `glabs protect` applies these branch rules to existing repositories
- Keys other than the ones above are ignored. `protectToBranch` in particular only exists under `startercode:`; inside a `branches:` entry it leaves the branch unprotected, so GitLab's group default applies. glabs warns about every unknown key when it loads the assignment, and `glabs config lint` lists them

## Issue replication options

Configure issue replication separately from startercode:

```yaml
issues:
  replicateFromStartercode: true
  issueNumbers: [1, 3]
  includeChildTasks: false
```

### Issue keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `replicateFromStartercode` | Copy issues from starter project | `false` | Requires `startercode` |
| `issueNumbers` | Which issue numbers to copy | `[1]` | Used only when replication is enabled |
| `includeChildTasks` | Expand issueNumbers by linked child tasks (GraphQL) | `false` | Resolves nested child tasks recursively |

### What is copied

Besides title and description, a replicated issue keeps:

- **Labels.** Missing labels are created in the target project first, with the colour and
  description of the source label, so the same label looks the same in every generated
  repository. A label that cannot be created is skipped — the issue is still replicated.
- **Assignees**, but only those who are members of the target project (inherited group
  memberships count). Everyone else is dropped: GitLab rejects the whole request for an
  assignee who is not a member, and in practice the source assignee is whoever wrote the
  starter code, who has no business being assigned in every student's repository.
- **The open/closed state.** A closed source issue is created and then closed.

Every replicated issue ends with an invisible marker, `<!-- glabs: startercode issue N -->`.
It is what lets [`glabs issue`](commands.md#issue) copy further startercode issues into the
repositories later without creating duplicates — so `issueNumbers` lists only what the
repositories get at `generate`; issues that should follow later are simply left out.

Two things are **not** copied, because they cannot be: **iterations** and **milestones** belong
to a group's own cadence, and a generated project lives under a different group, where the
source id does not exist.

**Example: Merge-only development branch**

```yaml
branches:
  - name: main
    protect: true
  - name: develop
    mergeOnly: true
    default: true
```

Result in GitLab UI:
- Allowed to merge: Developers and Maintainers
- Allowed to push and merge: No one

## Seeder options

Execute custom code to seed repositories:

```yaml
seeder:
  cmd: python
  args:
    - /path/to/generator.py
    - generate
    - "%s"
  name: Generator Bot
  email: generator@example.org
  toBranch: main
  protectToBranch: false
  signKey: <optional-gpg-key>
```

### Seeder keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `cmd` | Command to run | — | Required if seeder block exists |
| `args` | Arguments to pass | — | `%s` replaced with repo path |
| `name` | Git author name | — | For commits |
| `email` | Git author email | — | For commits |
| `toBranch` | Branch to commit to | `main` | |
| `protectToBranch` | Protect after seeding | `false` | |
| `signKey` | GPG private key | — | Optional; you'll be prompted for passphrase |

### Example: Python generator

```yaml
seeder:
  cmd: python3
  args:
    - /home/instructor/generators/coursework.py
    - "%s"
  name: Course Generator
  email: generator@hm.edu
```

The script receives the repo path and can generate files, directories, build scripts, etc.

## Clone options

Configuration for `glabs clone`:

```yaml
clone:
  localpath: /tmp/work
  branch: main
  force: false
```

### Clone keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `localpath` | Where to clone | `.` | Current directory |
| `branch` | Checkout branch | `main` | |
| `force` | Remove existing before clone | `false` | |

## Release options

Configure release workflow (merge requests, Docker builds):

```yaml
release:
  mergeRequest:
    source: develop           # Branch with new features
    target: main              # Production branch
    pipeline: true            # Wait for CI to pass
  dockerImages:
    - myapp/service
    - myapp/frontend
```

### Release keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `mergeRequest.source` | Feature branch | `develop` | Where students work |
| `mergeRequest.target` | Production branch | `main` | Where code goes live |
| `mergeRequest.pipeline` | Wait for CI | `false` | Require passing checks |
| `dockerImages` | Images to build | `[]` | Creates container registry entries |

**Notes:**

- Container registry is auto-enabled when `dockerImages` is set
- Enables GitLab Flow workflow for releases
- Works with CI/CD pipeline to build/deploy

## Merge Request options

Control how merge requests are merged in every generated project:

```yaml
<assignment>:
  mergeRequest:
    mergeMethod: merge        # merge | semi_linear | ff
    squashOption: default_off  # never | always | default_off | default_on
    pipeline: false           # Require successful pipeline before merge
    skippedPipelinesAreSuccessful: false
    allThreadsMustBeResolved: false
    statusChecksMustSucceed: false
    approvals:
      settings:
        preventApprovalByMergeRequestCreator: true
        preventApprovalsByUsersWhoAddCommits: false
        preventEditingApprovalRulesInMergeRequests: false
        requireUserReauthenticationToApprove: false
        whenCommitAdded: removeAllApprovals
      rules:
        - name: review-main
          branch: main
          usernames: [myusername]
          groups: []
          requiredApprovals: 1
        - name: review-release
          branches: [release, stable]
          usernames: [release-owner]
          groups: [mpd/tutors]
          requiredApprovals: 2
```

### Merge Request keys

| Key | Purpose | Default | Notes |
|---|---|---|---|
| `mergeRequest.mergeMethod` | Merge strategy for all MRs | `merge` | Applied at project creation |
| `mergeRequest.squashOption` | Squash-on-merge setting | `default_off` | Applied at project creation |
| `mergeRequest.pipeline` | Pipelines must succeed | `false` | Maps to GitLab merge check |
| `mergeRequest.skippedPipelinesAreSuccessful` | Treat skipped pipelines as successful | `false` | Only relevant when `mergeRequest.pipeline=true` |
| `mergeRequest.allThreadsMustBeResolved` | All threads must be resolved | `false` | Maps to GitLab merge check |
| `mergeRequest.statusChecksMustSucceed` | Status checks must succeed | `false` | Maps to GitLab merge check |
| `mergeRequest.approvals` | Approval configuration block | `{}` | Contains `settings` and `rules` |
| `mergeRequest.approvals.settings` | Project-level approval settings | `{}` | Maps to GitLab approval settings API |
| `mergeRequest.approvals.settings.preventApprovalByMergeRequestCreator` | Prevent approval by MR creator | unset | Inverted and mapped to GitLab `merge_requests_author_approval` |
| `mergeRequest.approvals.settings.preventApprovalsByUsersWhoAddCommits` | Prevent approval by committers | unset | Maps to GitLab `merge_requests_disable_committers_approval` |
| `mergeRequest.approvals.settings.preventEditingApprovalRulesInMergeRequests` | Prevent editing rules in MRs | unset | Maps to GitLab `disable_overriding_approvers_per_merge_request` |
| `mergeRequest.approvals.settings.requireUserReauthenticationToApprove` | Require user re-authentication to approve | unset | Maps to GitLab `require_reauthentication_to_approve` |
| `mergeRequest.approvals.settings.whenCommitAdded` | Approval reset mode on push | unset | `keepApprovals` \| `removeAllApprovals` \| `removeCodeOwnerApprovalsIfTheirFilesChanged` |
| `mergeRequest.approvals.rules` | Project approval rules (per protected branch) | `[]` | Applied by `generate` and `protect` |
| `mergeRequest.approvals.rules[].name` | Rule name in GitLab | auto (`glabs-approval-<branch>`) | For multiple branches in one rule, branch name is appended |
| `mergeRequest.approvals.rules[].branch` | Single target branch | — | Convenience alias for one branch |
| `mergeRequest.approvals.rules[].branches` | Target branches | `[]` | Each branch becomes one project approval rule |
| `mergeRequest.approvals.rules[].usernames` | Approvers (GitLab usernames) | `[]` | `@` prefix is allowed and removed automatically |
| `mergeRequest.approvals.rules[].groups` | Approver groups (full path or numeric ID) | `[]` | Example full path: `mpd/tutors` |
| `mergeRequest.approvals.rules[].multiMemberGroupsOnly` | Only apply rule for groups with more than one member | `false` | Skipped for `per: student` and one-person groups |
| `mergeRequest.approvals.rules[].requiredApprovals` | Required number of approvals | `0` | `0` + empty usernames/groups removes an existing rule |

Note: Email addresses and numeric user IDs are not accepted in `mergeRequest.approvals.rules[].usernames` and result in an explicit error. Use usernames only.

Note: Approval rules for branches that are not protected in the target project are skipped with a warning; other valid approval rules are still applied.

Requirements for approval rules:
- Each target branch must exist in the repository.
- Each target branch must be protected (configured with `protect: true` or `mergeOnly: true`).
- Configured approvers must have project/group access in GitLab so they are eligible approvers.
- Rules with `multiMemberGroupsOnly: true` are only applied for `per: group` projects with more than one member.

### Merge method values

| Value | GitLab UI name | Description |
|---|---|---|
| `merge` | Merge commit | Always create a merge commit (GitLab default) |
| `semi_linear` | Merge commit with semi-linear history | Require a linear history; fast-forward commits are rebased before merge |
| `ff` | Fast-forward merge | No merge commits; only fast-forward merges allowed |

### Squash option values

| Value | GitLab UI name | Description |
|---|---|---|
| `never` | Do not allow | Squashing is disabled; the checkbox is hidden |
| `always` | Require | Every MR is squashed automatically; the checkbox is hidden |
| `default_off` | Allow | Squash checkbox visible but unchecked by default (GitLab default) |
| `default_on` | Encourage | Squash checkbox visible and checked by default |

> **Warning:**
> Although the GitLab UI sometimes displays squash settings in the context of individual branch rules, **squash options are always project-wide**. Changing the squash setting in any branch rule or merge request rule will affect all branches in the project. There is currently no way to configure squash behavior per branch. This is a known limitation of GitLab, even if the UI suggests otherwise.

**Example:**

```yaml
blatt01:
  mergeRequest:
    mergeMethod: ff          # Students must keep a linear history
    squashOption: always     # All commits squashed into one on merge
    pipeline: true           # Block merge until latest pipeline succeeds
    skippedPipelinesAreSuccessful: false
    allThreadsMustBeResolved: true
    statusChecksMustSucceed: true
    approvals:
      settings:
        preventApprovalByMergeRequestCreator: true
        preventApprovalsByUsersWhoAddCommits: false
        preventEditingApprovalRulesInMergeRequests: false
        requireUserReauthenticationToApprove: false
        whenCommitAdded: removeAllApprovals
      rules:
        - name: review-main
          branch: main
          usernames:
            - instructor
          requiredApprovals: 1
        - name: review-release
          branches: [release]
          usernames:
            - release-owner
          groups:
            - mpd/tutors
          multiMemberGroupsOnly: true
          requiredApprovals: 2
        - name: no-review-next
          branch: next
          usernames: []
          groups: []
          requiredApprovals: 0
```

## Full example

```yaml
# ~/.glabs.yaml
gitlab:
  host: https://gitlab.lrz.de
  token: glpat-XXXXXXXXXXXXX

coursesfilepath: ~/courses
courses:
  - mpd
  - vss
```

```yaml
# ~/courses/mpd.yaml
mpd:
  coursepath: teaching/2024ss/mpd
  semesterpath: semester-1
  useCoursenameAsPrefix: false

  students:
    - alice.mueller@hm.edu
    - bob.schmidt@hm.edu

  groups:
    team-1:
      - alice.mueller@hm.edu
      - charlie.weber@hm.edu

  blatt01:
    assignmentpath: blatt-01
    per: student
    accesslevel: developer
    description: Assignment 1 - Data Structures

    startercode:
      url: git@gitlab.lrz.de:teaching/2024ss/mpd/starter-blatt01.git
      fromBranch: template
      toBranch: main

    branches:
      - name: main
        protect: true
      - name: develop
        mergeOnly: true
        default: true

    issues:
      replicateFromStartercode: true
      issueNumbers: [1]

  blatt02:
    assignmentpath: blatt-02
    per: group
    startercode:
      url: git@gitlab.lrz.de:teaching/2024ss/mpd/starter-blatt02.git
```


<a name="Workfowservice"></a>
## Workflow service


**Workflow Service**

Workflow service provide capability to run task, action from any defined workflow.

Nested `run` actions inherit the caller's parameters when `params` is omitted.
An explicit `params` map supplies the child parameters, including an empty map.
Inline pipeline requests resolve action outputs when their actions execute;
rerunning a retained workflow uses the current invocation's outputs.

### Require a minimum Endly version

Declare `minEndlyVersion` once at the top of the entry YAML file.

```yaml
minEndlyVersion: "0.96.2"
pipeline:
  ready:
    action: nop
```

Endly compares the minimum with `endly -v` using semantic version ordering.
An optional leading `v` is accepted. A malformed version or an older runtime
fails the run before workflow initialization and actions. Omitting the field
keeps the existing behavior. When a file runs as a nested workflow its own
minimum is ignored. Launching that file directly makes it the entry workflow.

Use a binary that supports this check. Older binaries may ignore the field.

### Limit concurrent actions

Set `asyncLimit` on a `multiAction` task to bound the number of its async
actions in flight. A positive integer or a workflow expression is accepted.
Omitting the limit starts every eligible async action together.

```yaml
pipeline:
  jobs:
    multiAction: true
    asyncLimit: 2
    alpha:
      action: workflow:run
      URL: alpha.yaml
      ':async': true
      failOnAssertion: true
    beta:
      action: workflow:run
      URL: beta.yaml
      ':async': true
      failOnAssertion: true
    gamma:
      action: workflow:run
      URL: gamma.yaml
      ':async': true
      failOnAssertion: true
```

Each child gets its own execution stack. Leave `sharedState` off, treat
inherited maps as read-only, and use distinct session IDs and output paths.
Synchronous actions in the same task can overlap the workers and do not count
against the limit. Put dependent work in the next task. Endly waits for all
workers and reports their errors in declaration order before advancing.

### Conditional work from prior outputs

`when` can evaluate nested fields and indexed collections from a completed action.
For example, if `probe` returned a structured application observation, a condition
can use `$probe.StructuredContent.apps[0].state:running`. These are Endly output
paths; they do not require an XML XPath document or a separate orchestration layer.
An explicit `post` can retain the observation for later steps:

```yaml
post:
  currentApp: $StructuredContent
```

Use positive evidence for each branch. A readiness workflow can inspect once,
open only when `$currentApp.apps[0].state:stopped`, re-inspect only after the current
open action has reported success, and run dependent work when
`$currentApp.apps[0].state:running && $currentApp.apps[0].ready:true`.
The response shape here is illustrative: the selected service must actually
provide these observations. A running process alone does not prove that the
intended document or inbox is usable.

Missing fields, an empty collection, unknown state, and an unfinished operation
must not be interpreted as a stopped application or permission to retry input.
Poll an existing operation by its identifier rather than repeating its opening,
typing, export, or submission action. Add a final current-run result assertion and run with
`FailOnAssertion` enabled on the workflow run request, so skipped dependent work
cannot be mistaken for successful completion.

Shared contexts can retain results from a previous invocation when a step is
skipped. Reset invocation-local status variables in an unconditional first step,
then set them in the relevant action's `post`. For example, initialize
`currentLaunchStatus = notStarted`, publish
`currentLaunchStatus = $StructuredContent.executionStatus` from the open action,
and gate re-inspection with `$currentLaunchStatus:succeeded`. Similarly reset a
current-read completion marker and include it in the final assertion. Do not let
an old `$read` result satisfy completion when this invocation skipped the read.
Keep retained receipts/history separate from these current-run markers.

[The conditional readiness regression](conditional_readiness_test.go) exercises
this pattern through the workflow engine with synthetic service responses. It
checks that an already-ready app needs one inspection and no launch, a stopped
app opens once and is independently rechecked, and uncertain states fail the
readiness gate without launching again. It does not qualify a desktop executor
or a mailbox-reading adapter.

| Service Id | Action | Description | Request | Response |
| --- | --- | --- | --- | --- |
| workflow | run | run workflow  with specified tasks and parameters | [RunRequest](service_workflow_contract.go) | [RunResponse](service_workflow_contract.go) |
| workflow | goto | switch current execution to the specified task on current workflow | [GotoRequest](service_workflow_goto.go) | [GotoResponse](service_workflow_contract.go) 
| workflow | switch | run matched  case action or task  | [SwitchRequest](service_workflow_contract.go) | [SwitchResponse](service_workflow_contract.go) |
| workflow | exit | terminate execution of active workflow (caller) | n/a | n/a |
| workflow | fail | fail  workflow | [FailRequest](service_workflow_contract.go) | n/a  |


**Predefined workflows**

<a name="predefined_workflows">	</a>
**Predefined workflows**

Predefined set provides commonly used workflow for services, app to build, deploy and testing. 

[Workflows](../shared/workflow)



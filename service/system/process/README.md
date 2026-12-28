# Process service

## Local child processes

Use `process:launch` for a local executable that the workflow owns. It passes
literal arguments to the executable, creates an optional private output file,
and returns a handle for `process:terminate`. An existing file at either path
causes launch to fail. Paths are relative to the working directory.

```yaml
pipeline:
  server:
    action: process:launch
    directory: $workDir
    command: $serverBinary
    arguments: ["--port=0", "--write-port=port.txt"]
    outputFile: server.log
    readyFile: port.txt
    readyPattern: '^([0-9]+)\r?\n'
    timeoutMs: 10000
    post: {port: '$ReadyValue', serverHandle: '$Handle'}
  defer:
    stop:
      when: $IsDefined('serverHandle')
      action: process:terminate
      handle: $serverHandle
```

Without `readyFile`, launch returns after starting the child. With a file,
it waits up to 10 seconds by default for a regular file and an optional
regular expression match in the first 64 KiB. `ReadyValue` is the first
capture group or the whole match when there are no groups. Use a pattern
that recognizes a complete record, since the file can be partially written.

Readiness failure stops the child. Explicit termination waits for exit and
falls back to a kill after two seconds. Closing the owning context also
cleans up a child left running. The handle controls only the direct child,
so launch the executable in foreground mode.

## Existing shell and SSH actions

Process service is responsible for starting, stopping and checking the status of a custom application.
It uses SSH service.



### Usage

1. Starting process
```endly app.yaml ```
[app.yaml](usage/app.yaml)
```yaml
init:
  appPath: $Pwd()/my-app
pipeline:
  setSdk:
    action: sdk:set
    sdk: node:12
  build:
    action: exec:run
    checkError: true
    commands:
      - cd $appPath
      - npm install
      - npm test
  stop:
    action: process:stop
    input: react-scripts/scripts/start.js

  start:
    action: process:start
    directory: $appPath/
    watch: true
    immuneToHangups: true
    command: npm start
```

2. Stopping process

###

| Service Id | Action | Description | Request | Response |
| --- | --- | --- | --- | --- | 
| process | status | check status of an application | [StatusRequest](service_contract.go) | [StatusResponse](service_contract.go) | 
| process | start | start provided application | [StartRequest](service_contract.go) | [StartResponse](service_contract.go) | 
| process | stop | kill requested application | [StopRequest](service_contract.go) | [RunResponse](../exec/service_contract.go) | 


For POSIX processes whose arguments contain DSNs, spaces or shell metacharacters,
set `quoteArguments: true` on `process:start`. Command and argument strings are
then passed as literal shell arguments; the directory and output path are quoted
as well. The default remains false for existing workflows that intentionally
compose shell command text.

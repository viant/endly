## Version Control/Git Service

This service uses gopkg.in/src-d/go-git.v4 git client


| Service Id | Action | Description | Request | Response |
| --- | --- | --- | --- | --- |
| version/control | status | run version control check on provided URL | [StatusRequest](serivce_contract.go) | [Info](serivce_contract.go)  |
| version/control | checkout | if target directory already  exist with matching origin URL, this action only pulls the latest changes without overriding local ones, otherwise full checkout | [CheckoutRequest](serivce_contract.go) | [Info](serivce_contract.go) |


### Usage

### Resolve or fetch a branch

`vc/git:fetch` returns `Branch` and the full commit ID in `Revision`.
Omit `dest` and `requireFiles` for a remote lookup. With a matching local
clone, the action downloads missing Git objects without moving refs, writing
`FETCH_HEAD`, or touching the index or working files. Unreferenced objects
can be pruned by Git, so fetch again if the clone has been cleaned.

```yaml
pipeline:
  upstream:
    action: vc/git:fetch
    origin:
      URL: https://github.com/example/project.git
      credentials: '~/.secret/project.json|blowfish://env/PROJECT_KEY'
    branch: main
    dest:
      URL: $WorkingDirectory(../project)
    requireFiles:
      go.mod: '(?m)^module '
```

Use a canonical HTTPS URL. Redirects and URL credentials are rejected.
For public repositories omit `credentials`. Private repositories accept a
Scy `key` target, a plain token file, or a Scy `basic` target. Supply a secret
reference only. For a token the Git username is `x-access-token`. For
`basic` the stored username and password are used. The optional
`requireFiles` expressions run against files in the resolved commit.

### Checkout/pull


1. Basic checkout
    * ```endly -r=checkout```
    * [@checkout.yaml](checkout.yaml)
    ```yaml
    pipeline:
      checkout:
        action: vc/git:checkout
        origin:
          URL: https://github.com/src-d/go-git
        dest:
          URL: /tmp/foo
    ```
2. Private repo with basic auth
    * endly -c=myacount
    * ```endly -r=checkout```
    * [@checkout.yaml](checkout_private.yaml)
    ```yaml
    pipeline:
      checkout:
        action: vc/git:checkout
        origin:
          URL: https://github.com/myacount/myrepo.git
          credentials: myacount
        dest:
          URL: /tmp/myrepo
    ```
3. Private key based auth
    * ```endly -c=myacountpk -k=/path/key_rsa```  where username is git and password is pharaprase  
    * ```endly -r=checkout``` 
    * [@checkout.yaml](checkout_pk.yaml)
    ```yaml
    pipeline:
      checkout:
        action: vc/git:checkout
        origin:
          URL: git@github.com/myacount/myrepo.git
          credentials: myrepopk
        dest:
          URL: /tmp/myrepo
    ```

### Committing changes
  * endly -c=myacount
    * ```endly -r=commit```
    * [@commit.yaml](commit.yaml)
    ```yaml
    init:
      target:
        URL: ssh://127.0.0.1
        credentials: localhost
    
    pipeline:
      checkout:
        action: vc/git:checkout
        origin:
          URL: https://github.com/adrianwit/echo
        dest:
          URL: /tmp/echo
    
      update:
        action: exec:run
        target: $target
        commands:
          - echo ' ' >> /tmp/echo/app.go
    
      commit:
        action: vc/git:commit
        message: test commit
        credentials: git
        source:
          URL: /tmp/echo
    ```

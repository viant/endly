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

### Commit and push

`vc/git:commit` commits tracked modifications, deletions and staged changes
and then pushes by default. Use `localOnly: true` for a local commit.
`stagedOnly: true` limits it to files already staged. The two flags are
independent. Set both author fields to control attribution. A token provides
remote authentication and carries no author identity.

```yaml
init:
  - {name: repo, value: '$WorkingDirectory(../project)'}
  - {name: gitSecret, value: '~/.secret/project.json|blowfish://env/PROJECT_KEY'}
pipeline:
  save:
    action: vc/git:commit
    source:
      URL: $repo
    message: Update release pins
    authorName: Example Developer
    authorEmail: developer@example.org
    stagedOnly: true
    localOnly: true
  publish:
    action: vc/git:push
    source:
      URL: $repo
    branch: feature/release-pins
    origin:
      URL: https://github.com/example/project.git
      credentials: $gitSecret
```

Run just the save task for a local commit. The full example publishes the
current branch. The optional `branch` and `origin.URL` guards must match
the checked-out branch and configured origin. Push requires a single
origin URL without embedded HTTPS credentials or a separate push URL.
It never force-pushes and treats an up-to-date remote as success. After
a failed push, retry the publish task without making another commit.

Use the same `origin.credentials` reference for fetch, checkout (clone or
fast-forward pull), push and combined commit/push. Commit and push also
accept a top-level `credentials` reference for the configured origin.
Use one credential field per action. Local-only commit and status need
no network credentials.

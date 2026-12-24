# testenv-lcr

**Deploy a TLS-enabled container registry inside your Kind cluster.**

> "Pushing images to Docker Hub for every test was slow and cluttered my registry. testenv-lcr gives me a local, secure registry inside my test cluster - images push instantly and everything cleans up when I'm done."

## What problem does testenv-lcr solve?

Integration tests often need custom container images, but using external registries is slow and requires managing credentials. testenv-lcr deploys a secure, TLS-enabled registry inside your Kind cluster with auto-generated credentials and cert-manager integration.

## How do I use testenv-lcr?

Add it after testenv-kind in your testenv configuration:

```yaml
engines:
  - alias: with-registry
    type: testenv
    testenv:
      - engine: forge://testenv-kind
      - engine: forge://testenv-lcr
        spec:
          enabled: true
```

## How do I create image pull secrets for my namespaces?

Specify namespaces that need to pull images from the registry:

```yaml
- engine: forge://testenv-lcr
  spec:
    enabled: true
    imagePullSecretNamespaces:
      - default
      - my-app
      - system
```

## How do I pre-load images into the registry?

Push images during environment creation:

```yaml
- engine: forge://testenv-lcr
  spec:
    enabled: true
    images:
      - name: local://myapp:latest
      - name: quay.io/example/img:v1.2.3
        basicAuth:
          username:
            envName: QUAY_USER
          password:
            envName: QUAY_PASS
```

## How do I reference the registry in Helm values?

Use template expansion with the `TESTENV_LCR_FQDN` environment variable:

```yaml
- engine: forge://testenv-helm-install
  spec:
    charts:
      - name: my-app
        sourceType: local
        path: ./charts/my-app
        values:
          image:
            repository: "{{.Env.TESTENV_LCR_FQDN}}/my-app"
            tag: latest
```

## What environment variables does testenv-lcr provide?

| Variable | Example | Description |
|----------|---------|-------------|
| `TESTENV_LCR_FQDN` | `testenv-lcr.testenv-lcr.svc.cluster.local:5000` | Full registry address with port |
| `TESTENV_LCR_HOST` | `testenv-lcr.testenv-lcr.svc.cluster.local` | Registry hostname |
| `TESTENV_LCR_PORT` | `5000` | Port of the registry |
| `TESTENV_LCR_NAMESPACE` | `testenv-lcr` | Kubernetes namespace |
| `TESTENV_LCR_CA_CERT` | `/path/to/ca.crt` | Path to CA certificate |

## Does testenv-lcr need root rights?

No. forge pushes images through a port-forward on `127.0.0.1`, and only the nodes of the cluster learn the name of the registry. Your machine keeps its `/etc/hosts` and its container engine settings.

## How do I push an image after the environment exists?

Open a port-forward and push with the certificate authority and the credentials of the environment. The certificate is also valid for `127.0.0.1`.

```bash
kubectl port-forward -n testenv-lcr svc/testenv-lcr 5000:5000
podman push --cert-dir <directory with ca.crt> --creds <user>:<password> myapp:latest docker://127.0.0.1:5000/myapp:latest
```

## Which environment variable does testenv-lcr read?

`CONTAINER_ENGINE` names the program that holds your images, such as `docker` or `podman`.

## What's next?

- [schema.md](schema.md) - Configuration reference
- [MCP.md](../MCP.md) - MCP tool documentation
- [testenv-kind](../../testenv-kind/docs/usage.md) - Required: provides the Kubernetes cluster
- [testenv-helm-install](../../testenv-helm-install/docs/usage.md) - Install charts using registry images

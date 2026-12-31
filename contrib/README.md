# contrib/

Deployment and shell integration files for ap515-webui.

- `ap515-webui.service` — systemd system unit, hardened, DynamicUser.
- `ap515-webui.user.service` — systemd --user variant.
- `Caddyfile.example` — TLS + ldap-guard front door variants.
- `ap515-webui.bash` — Bash completion.
- `_ap515-webui` — Zsh completion.
- `ap515-webui.fish` — Fish completion.

The Dockerfile lives at the repo root; the env template is in `examples/ap515-webui.env.example`; see `docs/deployment.md` for the full guide.

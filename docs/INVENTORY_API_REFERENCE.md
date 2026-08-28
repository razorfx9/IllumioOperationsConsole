# Inventory API reference

The Monitoring > Inventory view is read-only. It uses the selected vaulted PCE
profile and never sends credentials across the Wails boundary.

## Collections

| Inventory area | Illumio Core REST API path |
| --- | --- |
| Workloads | `GET /api/v2/orgs/{org_id}/workloads` |
| Labels | `GET /api/v2/orgs/{org_id}/labels` |
| Label groups | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/label_groups` |
| Services | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/services` |
| IP lists | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/ip_lists` |
| Rule sets | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/rule_sets` |
| Virtual services | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/virtual_services` |
| Virtual servers | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/virtual_servers` |
| SecureConnect gateways | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/secure_connect_gateways` |
| Enforcement boundaries | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/enforcement_boundaries` |
| Firewall settings | `GET /api/v2/orgs/{org_id}/sec_policy/{pversion}/firewall_settings` |
| Security principals / user groups | `GET /api/v2/orgs/{org_id}/security_principals` |
| Pairing profiles | `GET /api/v2/orgs/{org_id}/pairing_profiles` |

`pversion` is selectable as `active` or `draft`. Object types that are not
available in the connected PCE version or license are shown as unavailable
without discarding the successful collections.

The workload table uses the documented workload `name`, `hostname`, `managed`,
`labels`, `interfaces`, `public_ip`, `os_id`, `os_detail`, and `created_at`
properties. For a managed workload, the paired timestamp is read from the
current `ven.status.managed_since` property, with the legacy
`agent.status.managed_since` shape supported for older PCE releases. A workload's
rule-set total is the number of unique rule-set scopes whose label selectors
match its assigned labels; nested label groups are expanded before matching.

## Official Illumio documentation

- [Security Policy Objects](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/out/en/rest-apis-26-1--saas-/security-policy-objects.html)
- [Overview of Policy Objects](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/Security-Policy/out/en/overview-of-security-policy/overview-of-policy-objects.html)
- [Workload Operations](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/out/en/rest-apis-26-1--saas-/about-workload-apis/workload-operations.html)
- [Workload Interfaces](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/out/en/rest-apis-26-1--saas-/about-workload-apis/workload-interfaces.html)
- [Rulesets and scopes](https://product-docs-repo.illumio.com/Tech-Docs/Core/24.5/REST-APIs/out/en/rulesets-and-rules/rulesets.html)
- [Security Principals](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/out/en/rest-apis-26-1--saas-/security-policy-objects/security-principals.html)
- [Asynchronous GET Collections](https://product-docs-repo.illumio.com/Tech-Docs/Core/26.1/REST-APIs/out/en/rest-apis-26-1--saas-/asynchronous-get-collections/async-job-operations.html)

Illumio synchronous collection responses are limited to 500 records. When a
collection reaches that limit, the console repeats it with
`Prefer: respond-async`, follows the job `Location`, respects `Retry-After`, and
downloads the result HREF. It does not send an undocumented offset parameter.

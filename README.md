# learning github actions , CI-CD things and deployment ... 
---

Goal --> to add security check in the pipeline before deploying the golang app live on internet 

ci - [code , build , test]{stage 1-3} , cd - [deploy]{stage 4}
ci secure checks --> 

stage 1: 
  - gitleaks
  - govulncheck
  - golangci-lint + gosec
  - Semgrep {SAST, excluding github-actions-mutable-action-tag}

stage 2: 
  - Hadolint
  - Trivy { CRITICAL/HIGH container CVEs }

stage 3:
  - Non-root container user check
  - HTTP security headers check
  - SonarQube scan & Quality Gate

stage 4:
  - OWASP ZAP baseline scan { DAST }

---
# erros occured with the deployment of the ci-cd pipeline 

  - semgrep check , cuz we passed `--error` , removed it with this --> `--exclude-rule "yaml.github-actions.security.github-actions-mutable-action-tag.github-actions-mutable-action-tag"` 

  - problem with sonar check , binaries { `/usr/bin/gpg-agent`  and `dirmngr` } , fixed with binaries installation --> 
  
  ```bash 
  sudo dnf swap -y gnupg2-minimal gnupg2-full
  ```
  - fixed "SONAR_HOST_URL" , correct url path uploaded on vars.github , needed the localhost:port config to go along aws sec measures ! 

  - added live app url to quick navigate and check if the app is working

---
## after successful completion of the secure ci/cd pipeline 
>> i destroyed the entire infra with terraform !!! 

#### if you want to test/replicate the workflow | you can do it but make sure you adjust the right creds as per your usage and environments ! 

## concepts i learned --> 
  - dealing with {vars, secrets} | sonar and docker tokens 
  - runners {used my own ec2 `c7i-flex.large` to run SonarQube tests }
  - correct host_url path allocation , and temporary inbound port open for live app check
  - research & mitigated errors with the help of ai

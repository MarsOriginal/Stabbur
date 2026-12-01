# Release candidates

Stabbur packages a Windows x64 executable and a universal macOS app for Intel and Apple silicon. A candidate is identified by a `vMAJOR.MINOR.PATCH` tag and its full Git commit. The maintainer reviews the candidate before publishing a GitHub Release.

## Prepare the source

1. Set the version in `packaging/build.py` and in both languages and the fixed version fields of `packaging/winres.json`.
2. Regenerate the Windows version resource from the repository root using `go-winres` v0.3.3. The icon and manifest also come from this resource. Review the resulting `.syso` alongside its JSON source.

   ```sh
   go install github.com/tc-hib/go-winres@v0.3.3
   go-winres make --arch amd64 --in packaging/winres.json --out stabbur
   python3 packaging/build.py --notices-only
   ```

3. Run the documented tests, including the browser workflow, and review the tagged source, packaging changes and `.github/workflows/release-candidate.yml`. The owner places the release tag on the approved commit.

## Build the distribution copy

The manual workflow must exist on the default branch and on the release tag. Dispatch it on the tag using GitHub CLI. For example, the command for the 1.0.3 preview follows.

```sh
gh workflow run release-candidate.yml --repo MarsOriginal/Stabbur --ref v1.0.3
```

The macOS build job checks out the tag, verifies modules, runs `go vet`, unit tests and `govulncheck` for all three output targets. It builds from the commit resolved by the tag, checks both Mac architectures with Apple `codesign` and uploads the candidate. A separate job downloads the same artifact by ID and creates GitHub build-provenance attestations over the packages and manifests. Both jobs require a successful conclusion. The workflow has no permission to publish releases.

Download `Stabbur-v1.0.3-candidate` from the completed run. Its four files are the Windows EXE, macOS ZIP, `BUILDINFO.json` and `SHA256SUMS`. Keep the inner macOS ZIP intact. Compare `BUILDINFO.json` against the reviewed commit, then verify each file before attaching these exact four files to the release draft. The following commands run in the extracted candidate directory with a recent GitHub CLI and Bash.

```sh
tag=v1.0.3
repo=MarsOriginal/Stabbur
read -r -p 'Reviewed full Git commit: ' commit
for asset in *.exe *.zip BUILDINFO.json SHA256SUMS; do
  gh attestation verify "$asset" --repo "$repo" --source-ref "refs/tags/$tag" \
    --source-digest "$commit" --deny-self-hosted-runners \
    --signer-workflow "$repo/.github/workflows/release-candidate.yml" || exit 1
done
shasum -a 256 -c SHA256SUMS
```

The macOS build job extracts the distribution ZIP, checks the signatures on both architectures and runs the packaged host on loopback with a temporary file. To run the same check on Windows before publishing the draft, run `python packaging/smoke.py <path-to-downloaded-exe>` from the reviewed source checkout. It checks guest and host access, retrieves the test file and stops the host.

The Windows preview is unsigned. The Mac app uses an ad-hoc signature and carries no Developer ID identity or Apple notarization. GitHub’s attestation identifies the build workflow, source and bytes.

Private repositories on GitHub Free, Pro and Team can run the packaging job. GitHub enables artifact attestations for these plans in public repositories. Private-repository attestations require Enterprise Cloud. [GitHub attestation availability](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations)

## Rehearse locally

Run `python3 packaging/release.py v1.0.3` with Git and Go on the command path after the tag exists locally. The builder extracts that tag into temporary storage, uses the packaging script from the tag, and places the four files in a new `dist/candidates/v1.0.3/` directory. `--output` selects another unused destination. Local builds can use different signing-tool bytes and are suitable for rehearsal.

Native macOS builds use `/usr/bin/codesign`. On Windows or Linux, pass `--rcodesign <executable>` from the apple-codesign release and `--go <executable>` if needed. Check the tool archive's SHA-256 against its upstream release before extracting it. [apple-codesign release and checksums](https://github.com/indygreg/apple-platform-rs/releases/tag/apple-codesign%2F0.29.0)

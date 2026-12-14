# Local diagnostics

The downloader does not send usage analytics or upload its diagnostics. Network
requests used to resolve and download selected components are unaffected.

For local troubleshooting, run the downloader with `REHLDS_TRACE_FILE` set to
a new local file path:

```sh
REHLDS_TRACE_FILE=slow-run.json go-rehlds-downloader --all
```

Open the file in the [Perfetto UI](https://ui.perfetto.dev/). It contains fixed
stage names, timings, aggregate counts and an exit code, not component choices,
credentials, input paths, or raw errors. Existing files are not overwritten.
Tracing is off unless explicitly requested, and trace write errors do not change
the installer exit code.

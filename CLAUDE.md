All development work must be linked to an issue.  create issue if not exist

Update project plan on status of project

Direction: docs/design/target-architecture.md is the agreed design. Follow it; change it by PR, not by working around it.

Team: three developers work in parallel. Read docs/team/README.md and your own brief there; ask which developer you are if not told. "controller review" means the checks under Control in that file.

Look: Sonarr 5.0.0.3190 (commit f8e9c8e) in the Castrarium purple theme (docs/design/theme-purple.css).

We replicate the behaviour of each source application 100% (which source owns what: section 3 of the design).  Make sure all urls in source work correct after rewrite in our code

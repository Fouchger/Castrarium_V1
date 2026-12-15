-- Issue tracking (#47). Modeled on seerr-team/seerr's server/entity/Issue.ts, IssueComment.ts,
-- and the IssueType/IssueStatus enums from server/constants/issue.ts (all read in full this
-- session, commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a). Lets a user report a problem with
-- an already-available title; unrelated to GitHub issues, this is an in-app end-user feature.

CREATE TABLE issues (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_type      SMALLINT NOT NULL,
    status          SMALLINT NOT NULL DEFAULT 1,
    problem_season  INT NOT NULL DEFAULT 0,
    problem_episode INT NOT NULL DEFAULT 0,
    media_id        BIGINT NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    created_by_id   BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    modified_by_id  BIGINT NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX issues_media_id_idx ON issues (media_id);
CREATE INDEX issues_created_by_id_idx ON issues (created_by_id);

CREATE TABLE issue_comments (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issue_id   BIGINT NOT NULL REFERENCES issues (id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX issue_comments_issue_id_idx ON issue_comments (issue_id);

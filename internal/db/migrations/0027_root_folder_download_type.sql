-- Settings > Folders' Type select gains a fourth option, "Download", so a
-- folder used as qBittorrent's own download directory can be tagged as
-- such instead of being forced into Movies/TV Series/Other (#342).
ALTER TABLE root_folder DROP CONSTRAINT root_folder_media_type_check;
ALTER TABLE root_folder
    ADD CONSTRAINT root_folder_media_type_check
    CHECK (media_type IN ('movie', 'tv', 'other', 'download'));

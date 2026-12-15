# internal/config

Configuration loading (env vars, config file, defaults) for every other package. No package here should read os.Getenv directly outside this one.

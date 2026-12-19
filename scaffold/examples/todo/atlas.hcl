env "ent" {
  src = "ent://internal/data/ent/schema"
  dev = "docker://mysql/8.4/todo"
  migration {
    dir = "file://deploy/migrations"
  }
}

env "deploy" {
  url = getenv("ATLAS_DATABASE_URL")
  migration {
    dir = "file://deploy/migrations"
  }
}

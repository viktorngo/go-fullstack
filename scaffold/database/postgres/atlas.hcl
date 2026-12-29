env "ent" {
  src = "ent://internal/data/ent/schema"
  dev = "docker://postgres/17/dev?search_path=public"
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

# The two lists under the home page's hero. To add a language or service, add a line: its name and
# its mark, the id of a <symbol> in site/icons.svg ("any" is a plain square, when it has none).
# They wrap, so they can keep growing. Rebuild with python3 tools/errorpages/build.py .
READS = [
    ("JavaScript", "js"),
    ("TypeScript", "ts"),
    ("Python", "python"),
    ("Go", "go"),
    ("Java", "java"),
    ("C, C++", "cpp"),
    ("Rust", "rust"),
    ("Ruby", "ruby"),
    ("PHP", "php"),
    ("C#", "dotnet"),
]
STARTS = [
    ("MongoDB", "mongodb"),
    ("PostgreSQL", "postgres"),
    ("MySQL", "mysql"),
    ("Redis", "redis"),
    ("RabbitMQ", "rabbitmq"),
    ("Kafka", "kafka"),
    ("Elasticsearch", "elastic"),
    ("NATS", "nats"),
    ("Meilisearch", "meili"),
    ("Memcached", "memory"),
    ("Mailpit", "mail"),
    ("S3 storage", "bucket"),
    ("ClickHouse", "clickhouse"),
    ("Qdrant", "qdrant"),
    ("Compose files", "docker"),
]

# 7. Use Local Docker and Docker Compose Instead of Cloud Providers for Development

## Status

Accepted (Subject to Change)

## Context

Developing Vendora locally requires running infrastructure dependencies such as PostgreSQL without incurring cloud billing risks, setting up cloud IAM/networking overhead, or adding cognitive friction before focusing on core domain logic and features. Cloud platforms like AWS, Google Cloud (GCP), and Microsoft Azure offer rich managed services, but adopting them early introduces unnecessary cost exposure and setup complexity for current local development, especially when local Docker workflows are already familiar and comfortable.

## Decision

We will use **Docker** and **Docker Compose** for local development environments instead of provisioning cloud services on **AWS**, **GCP**, or **Azure** for now.

- Local dependencies (such as PostgreSQL) will run in containerized local environments orchestrated via Docker Compose.
- Infrastructure configuration will remain simple and local-first so development stays fast and focused on building Vendora rather than managing cloud consoles, billing alerts, or remote environments.
- This decision is explicitly reversible and may be revisited later if deployment requirements, shared staging/production environments, or cloud-specific features justify moving to a cloud provider.

## Consequences

- **Positive:** Zero cloud cost risk during local development, lower mental friction to focus on coding the application, fast local iteration, and higher comfort using familiar Docker tooling.
- **Negative:** Local environments do not replicate every cloud-managed behavior or production networking/IAM detail, and migrating to AWS, GCP, or Azure later will require additional deployment and infrastructure setup.

# File Storage & Sharing Platform

## Project Overview

A Google Drive-like web application for secure file storage and sharing, allowing users to upload, organize, search, download, and share files and folders with other users and groups. The platform also aims to provide user access management, storage quota management, notifications, and account activity tracking.

The project is developed as a team assignment for the following university courses:

- Service-Oriented Architectures
- NoSQL Databases
- Information Security
- Software Development Methodology

The server-side application follows a microservices architecture, with an API Gateway serving as the single entry point for client requests. Each service is designed to handle a specific business domain and runs in its own Docker container.

## Table of Contents

- [Project Overview](#project-overview)
- [Features](#features)
- [System Architecture](#system-architecture)
  - [High-Level Architecture](#high-level-architecture)
  - [Architecture Diagram](#architecture-diagram)
  - [Backend Services](#backend-services)
  - [Service Communication](#service-communication)
- [Technology Stack](#technology-stack)
- [Current Status](#current-status)
- [Prerequisites](#prerequisites)
- [Getting Started](#getting-started)
- [Configuration](#configuration)
- [API Documentation](#api-documentation)
- [Database Structure](#database-structure)
- [Project Structure](#project-structure)
- [Development Workflow](#development-workflow)
- [Troubleshooting](#troubleshooting)
- [Future Improvements](#future-improvements)

## Features

The platform is designed to provide the following functionality. Items marked as planned are not implemented yet.

### User Management
- User registration and email verification
- Secure login with password and email-based one-time passwords (OTP)
- Password change and password recovery
- Sign-in with a magic link sent by email
- Role-based access control (regular users and administrators)
- Storage quota management and requests for a larger quota

### File and Folder Management
- Upload files and create new file versions
- Create and organize folders in a hierarchical structure
- Browse, rename, and delete files and folders
- Download files
- Storage quota enforcement
- Search files and folders (planned)
- Preview supported file types (planned)

### Sharing and Access Management (planned)
- Share files and folders with individual users or groups
- Create and manage user groups
- Manage group membership
- View shared content and manage sharing permissions
- Revoke previously granted access
- Inherit sharing permissions from parent folders

### Notifications
- View received notifications
- Receive notifications when files or folders are shared (planned)
- Get notified when new files are added to shared folders (planned)
- Receive notifications when shared files are updated (planned)

### Activity History and Analytics (planned)
- Track account activity, including file and folder operations
- View storage usage and file statistics
- Identify frequently accessed files
- View statistics about shared files

### Administration
- View registered users and their storage usage
- Review storage quota increase requests
- Approve or reject quota requests

## System Architecture

The application follows a **microservices architecture**, where the backend is divided into independent services, each responsible for a specific business domain.

The system consists of a client application, an API Gateway, and several backend microservices. Each service manages its own business logic and communicates with other services when necessary.

### High-Level Architecture

The main components of the system are:

- **Client Application** - provides the graphical user interface through which users interact with the platform
- **API Gateway** - acts as the single entry point for client requests and routes them to the appropriate backend service
- **Backend Microservices** - handle specific application domains, such as user management, file storage, sharing, notifications, and analytics
- **Databases and Storage** - each service uses the storage technology appropriate for the data it manages

All client-to-server communication is handled through the API Gateway, which exposes a REST API over HTTPS. Clients do not communicate directly with individual backend services.

### Architecture Diagram

The following diagram illustrates the main components of the system, their relationships, and the storage technologies used by individual services.

```mermaid
flowchart TB
    Client["Client Application"]
    Gateway["API Gateway"]

    subgraph Backend["Backend Microservices"]
        Users["Users Service"]
        Files["Files Service"]
        Sharing["Sharing Service"]
        Notifications["Notifications Service"]
        Analytics["Analytics Service"]
    end

    subgraph Storage["Data Storage"]
        UsersDB[("Users Database<br/>MongoDB (document)")]
        FilesDB[("Files Database<br/>MongoDB (document)")]
        ObjectStore[("Object Storage<br/>RustFS")]
        SharingDB[("Sharing Database<br/>Graph-oriented")]
        NotificationsDB[("Notifications Database<br/>Cassandra (wide-column)")]
        Redis[("Redis Cache")]
        Elasticsearch[("Elasticsearch Index")]
    end

    Client -->|"REST API (HTTPS)"| Gateway

    Gateway --> Users
    Gateway --> Files
    Gateway --> Sharing
    Gateway --> Notifications
    Gateway --> Analytics

    Users --> UsersDB

    Files --> FilesDB
    Files --> ObjectStore
    Files --> Redis
    Files --> Elasticsearch

    Files <-->|"Synchronous communication"| Users

    Sharing --> SharingDB
    Notifications --> NotificationsDB

    Files -.->|"File and folder events"| Sharing
    Files -.->|"File events"| Notifications
    Files -.->|"Activity events"| Analytics
    Sharing -.->|"Sharing events"| Notifications
```

*Note: The diagram represents the intended system architecture. The Sharing and Analytics services, Redis, Elasticsearch, and event-based communication are not implemented yet.*

### Backend Services

The backend consists of the following microservices:

#### API Gateway

The API Gateway is the entry point to the backend application. It receives incoming HTTP requests from the client and forwards them to the appropriate service based on the request path.

Its responsibilities include:

- routing requests to the appropriate microservice
- providing a unified API entry point for the client
- handling communication between the client and backend services
- verifying user sessions
- limiting the number of requests
- accepting only HTTPS connections

#### Users Service

The Users service manages user accounts and authentication-related information.

Its responsibilities include:

- user registration and login
- storing user credentials and roles
- managing basic user profile information
- managing storage quotas and quota requests
- providing user-related information to other services

User data is stored in MongoDB.

#### Files Service

The Files service manages files and folders stored on the platform.

Its responsibilities include:

- uploading and downloading files
- creating and organizing folders
- managing file and folder metadata
- handling file versions
- enforcing storage quotas in cooperation with the Users service

File metadata is stored in MongoDB, while the actual file content is stored in RustFS, an S3-compatible object storage system.

#### Sharing Service (planned)

The Sharing service will manage access permissions and sharing relationships between users and groups.

Its responsibilities include:

- sharing files and folders with individual users or groups
- creating and managing user groups
- managing group membership
- maintaining information about which users can access specific content
- handling access permissions, including permissions inherited from parent folders

The service will use a graph-oriented data model to represent sharing relationships and access permissions.

#### Notifications Service

The Notifications service manages notifications sent to users when relevant events occur on the platform.

Its responsibilities include:

- storing user notifications
- identifying users who should receive notifications
- notifying users when content is shared with them or when shared content is updated
- providing users with access to their notifications

Notification data is stored in Cassandra, a wide-column database. Currently, the service only lists existing notifications.

#### Analytics Service (planned)

The Analytics service will handle user activity history and account statistics.

Its responsibilities include:

- collecting user activity events
- maintaining activity history
- calculating account statistics
- providing information about storage usage, file types, frequently accessed files, and shared content

### Service Communication

The microservices are designed to use both synchronous and asynchronous communication patterns. Synchronous communication is implemented, while asynchronous communication is planned.

**Synchronous communication** is used when a service needs an immediate response from another service to complete an operation. For example, when a user uploads a file, the Files service communicates with the Users service to check the user's storage quota. The API Gateway also asks the Users service whether a session is still valid.

**Asynchronous communication** will be used for operations that can be processed in response to events without blocking the original request. For example:

- the Files service publishes events when files or folders are created or deleted
- the Sharing service processes these events to maintain access relationships
- the Notifications service processes sharing and file-version events to determine which users should be notified
- the Analytics service processes activity events to update user history and statistics

This separation allows services to handle their responsibilities independently and reduces direct dependencies between them.

## Technology Stack

The project uses the following programming languages, technologies, and tools:

| Component | Technology |
|---|---|
| Backend and API Gateway | Go |
| Frontend | React, Vite, JavaScript, CSS |
| API Communication | REST (JSON) |
| Client-gateway encryption | HTTPS (TLS 1.2 or newer) |
| Authentication | JWT (HS256), bcrypt password hashing, email OTP, magic link |
| Users Database | MongoDB |
| Notifications Database | Apache Cassandra |
| Files Database | MongoDB |
| Sharing Database | Graph database (planned) |
| File Storage | RustFS (S3-compatible object storage) |
| Caching | Redis (planned) |
| File Search | Elasticsearch (planned) |
| Local email testing | Mailpit |
| Containerization | Docker, Docker Compose |
| Container Orchestration | Kubernetes (planned) |

## Current Status

Implementation is ongoing. The following table tracks the development status of individual components.

| Component | Status |
|---|---|
| Client Application | In Progress (accounts, files and folders, storage, notifications, administration) |
| API Gateway | Implemented (routing, session check, rate limiting, CORS, HTTPS) |
| Users Service | Implemented (registration, login + OTP, magic link, passwords, roles, quotas, administration) |
| Files Service | In Progress (folders, files, versions, quota check; search and preview are planned) |
| Sharing Service | Planned |
| Notifications Service | In Progress (listing endpoint, test data seeded manually) |
| Analytics Service | Planned |
| Database Integration | Implemented for the Users, Files, and Notifications services |
| Docker Configuration | Implemented for all existing services |
| Kubernetes Configuration | Planned |

## Prerequisites

Before running the application, make sure the following tools are installed:

- Git
- Docker
- Docker Compose
- Node.js (20.19+ or 22.12+)
- [mkcert](https://github.com/FiloSottile/mkcert#installation), for creating a local HTTPS certificate

## Getting Started

### 1. Clone the Repository

```bash
git clone https://github.com/ivanastamenkovic/file-storage-sharing-platform.git
cd file-storage-sharing-platform
```

### 2. Configure Environment Variables

Create the environment configuration file based on the provided example:

```bash
cp .env.example .env
```

See the [Configuration](#configuration) section for more details.

### 3. Create a Local HTTPS Certificate

The client and the API Gateway work only over HTTPS. Run these commands once, from the project root:

```bash
mkcert -install
mkdir -p certs
mkcert -cert-file certs/localhost.pem -key-file certs/localhost-key.pem localhost 127.0.0.1 ::1
cp "$(mkcert -CAROOT)/rootCA.pem" certs/
chmod 700 certs
chmod 644 certs/localhost-key.pem
```

Restart the browser afterwards. The `certs/` directory is ignored by Git. Never commit or share the private key.

### 4. Start the Application

Start the backend services and databases:

```bash
docker compose up --build
```

To run the containers in detached mode:

```bash
docker compose up --build -d
```

Start the client application in another terminal:

```bash
cd client
npm install
npm run dev
```

The application is available at the following addresses:

| Address | Purpose |
|---|---|
| https://localhost:5173 | Client application |
| https://localhost:8080 | API Gateway |
| http://localhost:8025 | Mailpit, where all emails sent by the application arrive |
| http://localhost:9001 | Object storage console |

After registration, open the confirmation email in Mailpit. The code for signing in arrives there as well.

To create an administrator, set `ADMIN_EMAIL` in `.env`, run `docker compose up -d users`, and register with that address.

### 5. Stop the Application

```bash
docker compose down
```

The stored data is kept. Adding the `-v` option also deletes all databases and uploaded files.

*Instructions for Kubernetes deployment will be added as the implementation progresses.*

## Configuration

Application configuration is managed through environment variables and configuration files.

Sensitive information, such as database credentials, authentication secrets, private keys, and service connection strings, should not be committed to the repository.

The `.env.example` file contains all environment variables with values for local development. The most important ones are:

| Variable | Description |
|---|---|
| `JWT_SECRET` | Key for signing sessions, at least 32 characters. Use your own random value outside local development. |
| `OBJECT_STORE_SECRET_KEY` | Password for the object store. Use your own random value outside local development. |
| `ADMIN_EMAIL` | Email address of the first administrator |
| `APP_BASE_URL` | Client address used in email links |
| `CORS_ALLOWED_ORIGINS` | Client addresses allowed to call the gateway |
| `DEFAULT_STORAGE_QUOTA_BYTES`, `MAX_STORAGE_QUOTA_BYTES` | Quota of a new account and the largest quota that can be requested |
| `SESSION_TTL` | Session duration |
| `PASSWORD_MIN_AGE`, `PASSWORD_MAX_AGE` | How soon a password can be changed again and when it expires |
| `PASSWORD_MAX_ATTEMPTS`, `PASSWORD_ATTEMPTS_LOCKOUT` | Allowed number of wrong passwords and the duration of the block |
| `RATE_LIMIT_REQUESTS`, `RATE_LIMIT_WINDOW` | Allowed number of requests in a period |


## API Documentation

The API Gateway exposes a REST API that provides access to the functionality of the backend services.

Protected routes require an `Authorization: Bearer <token>` header.

### Users

| Method | Route | Access |
|---|---|---|
| POST | `/api/users/register` | Public |
| POST | `/api/users/confirm` | Public |
| POST | `/api/users/login` | Public |
| POST | `/api/users/login/verify` | Public |
| POST | `/api/users/password-reset/request` | Public |
| POST | `/api/users/password-reset/confirm` | Public |
| POST | `/api/users/magic-link/request` | Public |
| POST | `/api/users/magic-link/verify` | Public |
| POST | `/api/users/logout` | User |
| GET | `/api/users/password/status` | User |
| POST | `/api/users/password/change` | User |
| GET, POST | `/api/users/quota-requests` | User |
| GET | `/api/users/admin/users` | Administrator |
| GET | `/api/users/admin/quota-requests` | Administrator |
| POST | `/api/users/admin/quota-requests/{id}/decision` | Administrator |

### Files

| Method | Route | Access |
|---|---|---|
| GET, POST | `/api/files/folders` | User |
| PATCH, DELETE | `/api/files/folders/{id}` | User |
| POST | `/api/files/files` | User |
| PATCH, DELETE | `/api/files/files/{id}` | User |
| GET | `/api/files/files/{id}/download` | User |
| PUT | `/api/files/files/{id}/content` | User |
| GET | `/api/files/usage` | User |

### Notifications

| Method | Route | Access |
|---|---|---|
| GET | `/api/notifications/` | User |

Errors are returned as JSON with a code and a message:

```json
{
  "error": "FOLDER_NOT_FOUND",
  "message": "..."
}
```

Validation errors in the Users service also contain a `fields` object with a message for each invalid field.

## Database Structure

Each microservice manages its own data using a database suited to its specific requirements.

| Service | Database Type | Stored Data |
|---|---|---|
| Users | MongoDB (document) | Accounts, credentials (hashed), status, tokens, login challenges, quota requests |
| Files | MongoDB (document) | File and folder metadata |
| Sharing | Graph-oriented (planned) | Users, groups, memberships, sharing relationships |
| Notifications | Cassandra (wide-column) | User notifications, partitioned by `user_id` |
| Analytics | To be determined | Activity history and analytical data |

Additional storage components:

- **Object Storage** - stores the actual content of uploaded files
- **Redis** (planned) - caches frequently accessed files
- **Elasticsearch** (planned) - maintains an index of files and folders for search operations

Collections, indexes, and tables are created automatically when the services start.

## Project Structure

The repository contains the client application, API Gateway, and backend microservices.

```text
file-storage-sharing-platform/
├── client/
│   └── src/
├── deploy/
├── docs/
├── pkg/
├── services/
│   ├── analytics/
│   ├── files/
│   ├── gateway/
│   ├── notifications/
│   ├── sharing/
│   └── users/
├── .env
├── .env.example
├── .gitignore
├── docker-compose.yml
├── go.mod
├── go.sum
└── README.md
```

## Development Workflow

The project is developed collaboratively using Git, GitHub, and Trello.

The team uses **GitHub** for version control, code collaboration, and code reviews, while **Trello** is used for task management, tracking development progress, and organizing team activities.

The development workflow follows these principles:
- **Main branch** - contains stable and integrated code
- **Feature branches** - used for developing individual features and fixes
- **Pull Requests** - used to review and merge changes into the main branch
- **Code Reviews** - changes are reviewed before merging

### Branch Naming Convention

Examples:

```text
feature/user-registration
feature/file-upload
feature/file-sharing
fix/login-validation
docs/update-readme
```

## Troubleshooting

**The gateway stops with `could not load the TLS certificate`**

The certificate is missing or expired. Repeat the [certificate step](#3-create-a-local-https-certificate). If the message contains `permission denied`, run `chmod 644 certs/localhost-key.pem`.

**The client does not start and reports a missing file in `certs`**

The certificate has not been created yet. Follow the same step.

**The browser says that the connection is not private**

Run `mkcert -install` and restart the browser.

**`Client sent an HTTP request to an HTTPS server`**

The address starts with `http://`. Use `https://`.

**502 Bad Gateway**

A service is still starting or has stopped. Check it with `docker compose ps` and `docker compose logs <service>`.

**A code change is not visible**

Rebuild the containers with `docker compose up -d --build`.

## Future Improvements

- Sharing files and folders with users and groups
- Asynchronous communication and automatically generated notifications
- File preview and search
- Activity history and analytics
- Caching with Redis and tracing with Jaeger
- Encrypted communication between services
- Kubernetes deployment

---

## License

This project was developed for educational purposes as part of university coursework.
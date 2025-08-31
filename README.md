# PullPanda 🐼

An automated GitLab issue resolution bot powered by Claude AI. PullPanda listens for new GitLab issues, analyzes them using Claude, creates fixes, and submits merge requests automatically.

## Setup

### Prerequisites
- Go 1.21+
- Git configured with access to your GitLab repository
- GitLab project with webhook permissions
- Claude API access (Anthropic)

### Local Setup

1. **Clone and build**
   ```bash
   git clone <this-repo>
   cd pullpanda
   make install
   ```

2. **Configure environment variables**
   ```bash
   cp .env.template .env
   # Edit .env with your actual values
   ```

3. **Set up Git credentials** (Required for repository operations)

   **Option A: SSH Keys (Recommended)**
   ```bash
   # Generate SSH key if you don't have one
   ssh-keygen -t ed25519 -C "pullpanda@yourdomain.com"

   # Add to GitLab SSH keys in your profile settings
   cat ~/.ssh/id_ed25519.pub

   # Use SSH URL in REPO_CLONE_URL
   export REPO_CLONE_URL="git@gitlab.com:username/project.git"
   ```

   **Option B: HTTPS with Token**
   ```bash
   # Use your GitLab token in the URL
   export REPO_CLONE_URL="https://oauth2:your-gitlab-token@gitlab.com/username/project.git"
   ```

4. **Git configuration**
   - PullPanda will automatically set default git config (name: "pullpanda", email: "pullpanda@example.com")
   - To use custom git config, set globally before running:
   ```bash
   git config --global user.name "Your Bot Name"
   git config --global user.email "bot@yourcompany.com"
   ```

### Environment Variables

| Variable | Description | Example |
|----------|-------------|---------|
| `GITLAB_TOKEN` | GitLab personal access token with API permissions | `glpat-xxxxxxxxxxxxxxxxxxxx` |
| `CLAUDE_API_KEY` | Anthropic Claude API key | `sk-ant-api03-xxxxxx` |
| `GITLAB_PROJECT_ID` | Your GitLab project ID (found in project settings) | `12345678` |
| `REPO_CLONE_URL` | Repository clone URL with authentication | `git@gitlab.com:user/repo.git` |
| `CLAUDE_MODEL` | Claude model to use (optional) | `claude-3-5-sonnet-20241022` |

### GitLab Configuration

1. **Create Personal Access Token**
   - Go to GitLab → Profile → Access Tokens
   - Create token with scopes: `api`, `read_repository`, `write_repository`
   - Copy the token to your `.env` file

2. **Find Project ID**
   - Go to your GitLab project → Settings → General
   - Copy the Project ID number

3. **Set up Webhook**
   - Go to your GitLab project → Settings → Webhooks
   - Add webhook URL: `http://your-server:5000/webhook` (or see Cloudflare tunnel setup below)
   - Select trigger: `Issues events`
   - Save webhook

4. **Repository Permissions**
   - Ensure your GitLab token has push access to the repository
   - For SSH: Add your public key to GitLab SSH keys
   - For HTTPS: Use token-based authentication in clone URL

### Running

```bash
# Start the server
make run

# Or with go run (for development)
make dev
```

The server runs on port 5000 and exposes:
- `POST /webhook` - GitLab webhook endpoint
- `GET /pending` - List pending issues
- `POST /process/:id` - Manually trigger issue processing

### Local Development with Cloudflare Tunnel

For local development without exposing ports directly, use Cloudflare tunnels to securely expose your webhook endpoint:

1. **Install Cloudflare tunnel (cloudflared)**
   ```bash
   # macOS
   brew install cloudflared

   # Linux
   wget https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64.deb
   sudo dpkg -i cloudflared-linux-amd64.deb

   # Or download from: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
   ```

2. **Start your PullPanda server locally**
   ```bash
   make run
   # Server will be running on localhost:5000
   ```

3. **Create a tunnel to expose your local server**
   ```bash
   # Quick temporary tunnel (no authentication needed)
   cloudflared tunnel --url http://localhost:5000

   # Alternative: Use the newer quick tunnel command
   cloudflared tunnel --url localhost:5000
   ```

   This will output a public URL like: `https://xyz-abc-123.trycloudflare.com`

   **If you get certificate errors**, use the quick tunnel method instead:
   ```bash
   cloudflared tunnel --url localhost:5000 --no-autoupdate
   ```

4. **Configure GitLab webhook with tunnel URL**
   - Go to your GitLab project → Settings → Webhooks
   - Use the tunnel URL: `https://xyz-abc-123.trycloudflare.com/webhook`
   - Select trigger: `Issues events`
   - Save webhook

5. **Keep both running**
   - Terminal 1: `make run` (PullPanda server)
   - Terminal 2: `cloudflared tunnel --url http://localhost:5000` (tunnel)

**Benefits:**
- No port forwarding or firewall configuration needed
- Secure HTTPS endpoint automatically
- No static IP or domain required
- Perfect for testing and development

**Note:** The tunnel URL changes each time you restart cloudflared. For production, consider setting up a [named tunnel](https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/) with a custom domain.

### How It Works

1. **Issue Created**: GitLab sends webhook when new issue is opened
2. **Analysis**: Claude AI analyzes the issue title, description, and repository context
3. **Solution**: Claude generates a unified diff to fix the issue
4. **Branch Creation**: Creates a new branch named `issue-{id}`
5. **Apply Changes**: Applies the generated diff to the repository
6. **Push & MR**: Commits changes and creates a merge request
7. **Completion**: Marks the issue as processed in the database

### Context Limitations

Currently, PullPanda provides Claude with:
- Issue title and description
- Repository README.md content

**Note**: Unlike interactive Claude sessions, this automated system only reads the README.md file for repository context. For better results:
- Keep your README.md comprehensive with architecture details
- Include code examples and project structure
- Document common patterns and conventions

Future versions may include broader codebase analysis.

### Troubleshooting

**Authentication Issues**
- Verify GitLab token has correct permissions
- Check SSH key is added to GitLab (for SSH URLs)
- Test git clone manually with your credentials

**Webhook Issues**
- Verify webhook URL is accessible from GitLab
- Check webhook is configured for "Issues events"
- Test with `curl -X POST localhost:5000/webhook`

**Processing Failures**
- Check server logs for detailed error messages
- Verify Claude API key and model availability
- Ensure git config is properly set

**Common Errors**
- `failed to push`: Git authentication not configured
- `failed to clone repository`: Invalid clone URL or permissions
- `Claude API error`: Check API key and quota limits

## Available Make Targets
- `make build` - Build the application to `bin/pullpanda`
- `make run` - Build and run the application
- `make dev` - Run directly with `go run` (for development)
- `make deps` - Download and tidy Go dependencies
- `make clean` - Remove build artifacts
- `make test` - Run tests
- `make build-prod` - Production build with optimizations
- `make install` - Install dependencies and build

## API Endpoints

### Webhook: Receive new issues
```bash
POST /webhook
```
GitLab sends this automatically when you open an issue.

### List pending issues
```bash
GET /pending
```

Returns JSON array of issues waiting for processing.

Example:
```json
[
  { "ID": 12, "Title": "Fix broken login button" },
  { "ID": 13, "Title": "Add export to CSV feature" }
]
```

### Process an issue
```bash
POST /process/:id
```
Triggers Claude to generate a fix, commits it, pushes a branch, and opens a merge request.

## License
Apache License Version 2.0
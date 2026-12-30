# This fork

Tracks `RuoJi6/ARTEX` and adds:

- **Repeating calendar plans.** A weekly plan used to resume and pause only the
  tasks bound to it, so once a bound task finished the plan never ran again. At
  the first tick of each new occurrence, every bound task that has finished is
  now re-created as a fresh task with the same settings, started, and bound to
  the plan in its place. Each occurrence is handled once; a task still running
  when an occurrence starts is left alone; the first occurrence seen after an
  upgrade is only recorded. See `Scheduler.spawnRepeatTasksAt` in
  `server/calendar_schedule.go`.
- **Updates come from this fork.** `selfupdate.Repo` points here, so the
  automatic and one-click updates cannot replace the binary with an upstream
  build that lacks the change above. With no release published here, no update
  is offered.

## Run it with Docker

`docker-compose.yml` pulls the published upstream image, which does not contain
these changes. Build the control plane from this checkout instead:

```sh
./install.sh --docker --yes        # first time only: writes .env
docker compose -f docker-compose.yml -f docker-compose.fork.yml up -d --build
```

`Dockerfile.source` builds the front end and the Go binary inside Docker, so
nothing has to be compiled on the host. Do not run `docker compose pull artex`
or `./update.sh --upgrade`: both switch back to the upstream image.

## Build a binary

```sh
./build.sh --target darwin/arm64     # or linux/amd64, windows/amd64
```

# Installation

File Browser is a single binary and can be used as standalone executable. However, it is also available as a [Docker](https://www.docker.com) image. The installation and first time setup is quite straightforward independently of which system you use.

## Binary

The recommended way to install this fork is to download a prebuilt binary from its own [releases page](https://github.com/yuxuebao/filebrowser/releases). Each release ships archives named `OS-ARCH-filebrowser.tar.gz` (`.zip` on Windows) for multiple architectures.

> [!NOTE]
>
> This fork does **not** publish a Homebrew tap, and the upstream `get.sh` / `get.ps1` installers fetch the archived upstream project — they will not install this fork. Always download from `github.com/yuxuebao/filebrowser/releases`. Pin a specific version (for example `v2.64.4`) rather than using a moving `latest` alias so you can verify what you run.

Pick the asset matching your OS and architecture from the releases page, then unpack the `filebrowser` binary and put it on your `PATH`.

### Unix (Linux / macOS)

```sh
VERSION=v2.64.4
OS=linux          # or darwin
ARCH=amd64        # or arm64, armv7, ...
curl -fsSLO "https://github.com/yuxuebao/filebrowser/releases/download/${VERSION}/${OS}-${ARCH}-filebrowser.tar.gz"
tar -xzf "${OS}-${ARCH}-filebrowser.tar.gz" filebrowser
sudo install -m 755 filebrowser /usr/local/bin/filebrowser
filebrowser -r /path/to/your/files
```

### Windows (PowerShell)

```powershell
$version = "v2.64.4"
$asset = "windows-amd64-filebrowser.zip" # or windows-arm64-filebrowser.zip
Invoke-WebRequest "https://github.com/yuxuebao/filebrowser/releases/download/$version/$asset" -OutFile $asset
Expand-Archive $asset -DestinationPath .
.\filebrowser.exe -r C:\path\to\your\files
```

Optionally verify the archive against the `filebrowser_<version>_checksums.txt` asset published alongside each release (for example `filebrowser_2.64.4_checksums.txt`).

File Browser is now up and running. Read the ["First Boot"](#first-boot) section for more information.

## Docker

File Browser is available as two different Docker images, which can be found on [Docker Hub](https://hub.docker.com/r/yuxuebao/filebrowser): a [bare Alpine image](#bare-alpine-image) and an [S6 Overlay image](#s6-overlay-image).

### Bare Alpine Image

```sh
docker run \
    -v filebrowser_data:/srv \
    -v filebrowser_database:/database \
    -v filebrowser_config:/config \
    -p 8080:80 \
    yuxuebao/filebrowser:v2.64.4
```

Where `filebrowser_data`, `filebrowser_database` and `filebrowser_config` are Docker [volumes](https://docs.docker.com/engine/storage/volumes/), where the data, database and configuration will be stored, respectively. The default configuration and database will be automatically initialized.

The default user that runs File Browser inside the container has UID 1000 and GID 1000. If, for one reason or another, you want to run the Docker container with a different user, please consult Docker's [user documentation](https://docs.docker.com/engine/containers/run/#user).

> [!NOTE]
>
> When using [bind mounts](https://docs.docker.com/engine/storage/bind-mounts/), that is, when you mount a path on the host in the container, you must manually ensure that they have the correct **permissions**. Docker does not do this automatically for you. The host directories must be readable and writable by the user running inside the container. You can use the [`chown`](https://linux.die.net/man/1/chown) command to change the owner of those paths.

File Browser is now up and running. Read the ["First Boot"](#first-boot) section for more information.

### S6 Overlay Image

The `s6` image is based on LinuxServer and leverages the [s6-overlay](https://github.com/just-containers/s6-overlay) system for a standard, highly customizable image. It should be used as follows:

```shell
docker run \
    -v /path/to/srv:/srv \
    -v /path/to/database:/database \
    -v /path/to/config:/config \
    -e PUID=$(id -u) \
    -e PGID=$(id -g) \
    -p 8080:80 \
    yuxuebao/filebrowser:v2.64.4-s6
```

Where:

- `/path/to/srv` contains the files root directory for File Browser
- `/path/to/config` contains a `settings.json` file
- `/path/to/database` contains a `filebrowser.db` file

Both `settings.json` and `filebrowser.db` will automatically be initialized if they don't exist.

File Browser is now up and running. Read the ["First Boot"](#first-boot) section for more information.

## First Boot

Your instance is now up and running. File Browser will automatically bootstrap a database, in which the configuration and the users are stored. You can find the address in which your instance is running, as well as the randomly generated password for the user `admin`, in the console logs.

> [!WARNING]
>
> The automatically generated password for the user `admin` is only displayed once. If you fail to remember it, you will need to manually delete the database and start File Browser again.

Although this is the fastest way to bootstrap an instance, we recommend you to take a look at other possible options, by checking [`config init`](cli/filebrowser-config-init.md) and [`config set`](cli/filebrowser-config-set.md), to make the installation as safe and customized as it can be.

If your goal is to have a public-facing deployment, we recommend taking a look at the [deployment](deployment.md) page for more information on how you can secure your installation.

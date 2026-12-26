<p align="center">
  <img src="../branding/banner.png" width="550"/>
</p>

> [!NOTE]
>
> **This fork is actively maintained.** The original upstream was archived on 2026-09-01; this fork continues from `v2.63.23` (first fork release `v2.63.24`; native bbolt since `v2.63.25`), with development on `develop` and releases cut from `master`. For the known inherited security issues and hardening guidance, read the [README](../README.md#security).

File Browser provides a file managing interface within a specified directory and it can be used to upload, delete, preview and edit your files. It is a **create-your-own-cloud**-kind of software where you can just install it on your server, direct it to a path and access your files through a nice web interface.

![Preview](static/example.gif)

## Contents

- [Installation](installation.md)
- [Upgrading](upgrading.md)
- [Customization](customization.md)
- [Authentication](authentication.md)
- [Command Execution](command-execution.md)
- [Configuration Reference](configuration.md)
- [Deployment](deployment.md)
- [Troubleshooting](troubleshooting.md)
- [Token revocation](token-revocation.md)
- [Command Line Usage](cli/filebrowser.md)

> [!IMPORTANT]
>
> Upgrading an existing instance? `v2.63.25` and later (including `2.64.x`) use a native bbolt database format instead of `storm/v3`, so databases written by the archived upstream (`<= v2.63.23`) or by fork `v2.63.24` cannot be reused. Follow [Upgrading](upgrading.md) before deploying `v2.63.25` or later.

Project-level documents live in the repository root: [README](../README.md), [Building File Browser](../CONTRIBUTING.md), [Security Policy](../SECURITY.md), [Code of Conduct](../CODE-OF-CONDUCT.md), [Changelog](../CHANGELOG.md) and [License](../LICENSE).

## Features

- **Easy Login System**

  ![Login screen](static/1.jpg)

- **Sleek Interface**

  ![File listing](static/2.jpg)

- **User Management**

  ![User management](static/3.jpg)

- **File Editing**

  ![File editor](static/4.jpg)

- **Custom Commands**

  ![Command runner](static/5.jpg)

- **Customization**

  ![Customization settings](static/6.jpg)

## Search behavior

The search box matches against **file and directory names only** — it does not index or read file contents. Queries are case-insensitive by default (unless case-sensitive search is enabled in settings) and match substrings of each entry's name. There is no full-text index, so searching for a word that appears inside a document will not find it. If you need content search, index your files with an external tool and use File Browser for browsing and management.

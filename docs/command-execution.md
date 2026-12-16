# Command Execution

> [!CAUTION]
>
> The **hook runner**, **hook authentication** and **interactive shell** functionalities have been disabled for all existent and new installations by default from version v2.33.8 and onwards, due to continuous and known security vulnerabilities. You should only use these features if you are aware of all of the security risks involved. For more up to date information, consult the upstream issue [#5199](https://github.com/filebrowser/filebrowser/issues/5199) (the original security disclosure; this fork does not host that issue tracker).

All three features share a single execution gate (`--disableExec`, default `true`) and a single command launcher. Hook commands are parsed with the same shell-style tokenizer, and child processes inherit only a small allowlist of host variables (`PATH`, locale, timezone, temp directory) plus the variables each feature documents below. Server-side secrets such as database passwords, API tokens and cloud credentials are never passed to hook commands.

## How a command line is split

The splitter follows different rules depending on the platform it runs on, because the same string would not start the same program otherwise:

- **Unix:** POSIX quoting rules. Whitespace separates words; single quotes keep everything literal; inside double quotes only `"`, `\`, `$` and `` ` `` can be backslash-escaped; outside quotes a backslash escapes the next character. An unclosed quote is an error rather than a silently truncated command.
- **Windows:** `CommandLineToArgvW`-compatible quoting. Whitespace separates words only outside double quotes; backslashes are literal everywhere, so paths such as `C:\Program Files\tool.exe` survive intact. Resolve paths with `DESTINATION` and `FILE` (absolute, environment-independent) rather than quoting them by hand. `\"` is accepted for compatibility with older hook strings, but `""` is the canonical escaped quote and is unambiguous at the end of a word: a backslash there is a path separator, not an escape.
- **Both:** separators in front of a word are never folded into it, and a command that is empty or only whitespace is rejected (`no command contained in ...`). A quoted empty word on Windows (`""`) is a real, empty argument.

## Hook Authentication

Hook authentication (`--auth.method=hook`) runs an external command on every login and is therefore subject to the same execution gate as the command runner. With the default `--disableExec=true`, all login attempts fail with `403` and a startup warning is printed. To use hook authentication, set `--disableExec=false` explicitly and accept the risks described above.

The hook receives `USERNAME` and `PASSWORD` via environment variables. Treat the hook process as a privileged component: it holds plaintext credentials, so keep the command short, avoid logging it, and prefer a dedicated low-privilege service account.

## Hook Runner

The hook runner is a feature that enables you to execute any shell command you want before or after a certain event. Right now, these are the events:

* Copy
* Rename
* Upload
* Delete
* Save

Also, during the execution of the commands set for those hooks, there will be some environment variables available to help you perform your commands:

* `FILE` with the full absolute path to the changed file.
* `SCOPE` with the path to user's scope.
* `TRIGGER` with the name of the event.
* `USERNAME` with the user's username.
* `DESTINATION` with the absolute path to the destination. Only used for **copy** and **rename.**

At this moment, you can edit the commands via the command line interface, using the following commands \(please check the flag `--help` to know more about them\):

```bash
filebrowser cmds add before_copy "echo $FILE"
filebrowser cmds rm before_copy 0
filebrowser cmds ls
```

Or you can use the web interface to manage them via **Settings** → **Global Settings**.

## Interactive Shell

Within File Browser you can toggle the shell (`< >` icon at the top right) and this will open a shell command window at the bottom of the screen. This functionality can be turned on using the environment variable `FB_DISABLE_EXEC=false` or the flag `--disableExec=false`.

By default no commands are available as the command list is empty. To enable commands these need to either be done on a per-user basis (including for the Admin user).

You can do this by adding them in Settings > User Management > (edit user) > Commands or to *apply to all new users created from that point forward* they can be set in Settings > Global Settings

> [!NOTE]
> 
> If using a proxy manager then remember to enable websockets support for the File Browser proxy

> [!NOTE]
> 
> If using Docker and you want to add a new command that is not in the base image then you will need to build a custom Docker image using `yuxuebao/filebrowser` as a base image.  For example to add 7z:
> 
> ```docker
> FROM yuxuebao/filebrowser
> RUN sudo apt install p7zip-full
> ```

## Related runtime flags

The execution gate is independent of the active-passive and snapshot runtime flags (`--roleFile`, `--healthAddress`, `--healthPort`, `--snapshotDir`, `--snapshotInterval`, `--snapshotKeep`). See [Configuration Reference](configuration.md) for their defaults and behavior.

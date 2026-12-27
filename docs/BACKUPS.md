# Backups

The backup module makes one encrypted archive of the system on a timer (every night at 03:30 unless you choose otherwise). Its settings are in host.env ([CONFIG.md](CONFIG.md)); the **Backups** page shows the archives, the last run and the next one.

The archives are encrypted with [age](https://age-encryption.org) to your public key. The private half was shown once, when the key was made, and isn't on the server. **Without it nobody can open a backup, you included.** Keep it in a password manager, and a copy somewhere else.

## Apps while they are copied

Apps from CirrusStore are paused while the archive is written, so a database is never copied half way through a write. A paused app doesn't answer. How long that takes depends on how much there is to copy: usually a few minutes. The apps go on as soon as the files are read, also when the backup fails or is stopped.

To leave them running, set `BACKUP_PAUSE_APPS=no` in host.env and run `sudo cirrusux-setup apply backup`. A database may then not open again from a backup. Containers you made yourself are never paused.

## A second place

Backups on the server's own disks don't survive a fire, a theft or a dying disk. Under **Copy off the server** you choose a second place, and from then on each backup is also sent there when it's finished. Nothing is sent before you save one.

- **Another machine (SFTP)**: a NAS, a friend's server, a rented box. The server makes a key of its own for this and shows its public half: add it to `~/.ssh/authorized_keys` of the account there, then press **Copy now**. An account that can only use SFTP is enough. The server also remembers which key that machine showed the first time, and stops copying if it ever changes.
- **Bucket (S3)**: any storage that speaks S3. Make a key that can only list, read, write and delete in that one bucket. The bucket has to exist already.

**Copies to keep** is how many of the newest stay there; older ones are deleted there once the new one has arrived whole. 0 keeps all. Only this server's own encrypted backups are ever sent or deleted; anything else in the folder is left alone. A server that is taken over could delete the copies too, so use a bucket with versioning or object lock if you want to be safe from that.

What was made before is sent as well, up to the number to keep. A copy that fails is retried after the next backup, and you get a [notice](NOTICES.md). The settings and keys are in `/var/lib/cirrusux/backup-copy`, for root only, the keys encrypted ([SECRETS.md](SECRETS.md)). The copy runs as `cirrusux-backup-copy.service`, with [rclone](https://rclone.org), and keeps a sleeping server awake until it's done.

## Checking and restoring

Under **Check or restore** you paste your private key, for one time:

- **Check the backup** opens it and reads all of it, and says which apps are in it. Nothing is changed.
- **Restore** one app puts its files back to how they were. The app has to be installed; it keeps its version and settings. The backup is unpacked first, while the app still runs, so a wrong key or a damaged backup changes nothing. The files it has now go to the archive (the Storage page), and come back by themselves if the app doesn't start with the old ones.

The key goes from your browser to the server over the panel's own encrypted connection. It is held in memory until the work is done, and is never saved, logged or put on a command line. Still, for that time it is on the server: someone who has already taken it over could read it. If you'd rather not, use the way below.

## Restoring by hand

On any machine with your key, `age`, `zstd` and `tar`:

```
age -d -i identity.txt FILE.tar.zst.age | tar --zstd -xf - -C /restore/here
```

To get a lost server back, install the system and CirrusUX again ([INSTALL.md](INSTALL.md)), fetch the newest archive from the second place, unpack it into an empty folder, and copy back what you need: `/etc/cirrusux`, `/var/lib/cirrusux`, `/var/lib/cirrusux-gateway` and `/srv/cirrusux` with their owners (`cp -a`). Then put back the keys that open the stored secrets, with `sudo cirrusux-setup restore-keys /restore/here` ([SECRETS.md](SECRETS.md#backups-and-a-new-server)).

Those keys are in the archive as they are, so whoever has your private key and an archive can open every secret in it. Delete the unpacked folder when you're done.

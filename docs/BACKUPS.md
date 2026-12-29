# Backups

The backup module makes one encrypted archive of the system on a timer (every night at 03:30 unless you choose otherwise). Its settings are in host.env ([CONFIG.md](CONFIG.md)); the **Backups** page shows the archives, the last run and the next one.

The archives are encrypted with [age](https://age-encryption.org) to your public key. The private half was shown once, when the key was made, and isn't on the server. **Without it nobody can open a backup, you included.** Keep it in a password manager **and** on paper or a USB stick somewhere safe. If it is only in the password manager, losing that means losing the backups too, the copy of the password manager itself included.

## Apps while they are copied

Apps from CirrusStore are paused while the archive is written, so a database is never copied half way through a write. A paused app doesn't answer. How long that takes depends on how much there is to copy: usually a few minutes. The apps go on as soon as the files are read, also when the backup fails or is stopped.

To leave them running, set `BACKUP_PAUSE_APPS=no` in host.env and run `sudo cirrusux-setup apply backup`. A database may then not open again from a backup. Containers you made yourself are never paused.

## A second place

Backups on the server's own disks don't survive a fire, a theft or a dying disk. Under **Copy off the server** you choose a second place, and from then on each backup is also sent there when it's finished. Nothing is sent before you save one.

- **Another machine (SFTP)**: a NAS, a friend's server, a rented box. The server makes a key of its own for this and shows its public half: add it to `~/.ssh/authorized_keys` of the account there, then press **Copy now**. An account that can only use SFTP is enough. The server also remembers which key that machine showed the first time, and stops copying if it ever changes. When a copy fails, the card says the likely cause in a sentence (the key isn't added yet, the port is closed, the name isn't found); the tool's own words are in `journalctl -u cirrusux-backup-copy`.
- **Bucket (S3)**: any storage that speaks S3. Make a key that can only list, read, write and delete in that one bucket. The bucket has to exist already.

**Copies to keep** is how many of the newest stay there; older ones are deleted there once the new one has arrived whole. 0 keeps all. Only this server's own encrypted backups are ever sent or deleted; anything else in the folder is left alone. A server that is taken over could delete the copies too, so use a bucket with versioning or object lock if you want to be safe from that.

What was made before is sent as well, up to the number to keep. A copy that fails is retried after the next backup, and you get a [notice](NOTICES.md). The settings and keys are in `/var/lib/cirrusux/backup-copy`, for root only, the keys encrypted ([SECRETS.md](SECRETS.md)). The copy runs as `cirrusux-backup-copy.service`, with [rclone](https://rclone.org), and keeps a sleeping server awake until it's done.

## A copy of your password manager

Under **Password manager** the server keeps encrypted copies of Proton Pass, for the day you lose your account there. It only reads: nothing in Proton Pass is changed, and what is deleted there stays in the copies made before. A copy is made just before each system backup, which takes it along, so it reaches your second place as well.

### Setting it up

Press **Set up** under **Password manager**. No terminal is needed:

1. **Backup key.** Paste it to check that you still have the right one. That happens in your browser; the key isn't sent or saved. A server without a backup key has no backups yet, and this card isn't shown there: see [INSTALL.md](INSTALL.md).
2. **Sign in.** The server gets Proton's own tool ready, and you sign in on Proton's own page. Two-factor codes and security keys work there. CirrusUX never sees your Proton password. If your Proton Pass has an extra password, type it in the wizard first.
3. **Vaults.** Choose the ones to copy. The server makes a token that can only read those, saves it encrypted, and signs out. The first copy starts at once.

Proton's tool needs a paid Proton plan.

- **A vault you add later isn't copied** until you press **Change**, sign in again and tick it too. The vaults you chose before are ticked already; one you untick is no longer copied. The page shows how many vaults were read.
- **The token ends** after a year. The copies then fail, and you get a [notice](NOTICES.md). Press **Change** and sign in again. The token before is deleted in Proton, or the wizard asks you to.
- The last 30 copies are kept, and always the one with the most items. If a vault, or all of them together, has far fewer items than in the copy before, you get a notice, and that earlier copy is kept too. So is the last copy with a vault you no longer tick. Up to 10 such copies are kept.

### With a token of your own

If you don't want the server signed in to your whole account, not even for those minutes, make the token yourself. On a computer where Proton's [`pass-cli`](https://protonpass.github.io/pass-cli/) is signed in:

```
pass-cli pat create --name cirrusux --expiration 1y
pass-cli pat access grant --personal-access-token-name cirrusux --role viewer --vault-name "Personal"
```

Repeat the second line for each vault. Then choose **Paste a token instead** in the wizard.

### How it is protected

- **The sign-in** reaches your whole Proton Pass until you have chosen. It is kept in memory only, by an account that exists only for it, and the server signs out as soon as it has the token. It also signs out if you close the wizard, if something fails, or after 10 minutes without an answer. If it can't, the wizard tells you to end the session in your Proton account.
- **The token** is saved encrypted, with the server's own key ([SECRETS.md](SECRETS.md)). It is decrypted only for the copy, in memory.
- **Your passwords** are never written to a disk in readable form. An account that exists only for those minutes reads them and encrypts them with [age](https://age-encryption.org) to your backup key's public half. It can write only to a folder in memory, which is never swapped out. Root only ever handles the encrypted copy.
- **Proton's tool** is downloaded from proton.me the first time, and again with each sign-in or new token. It is kept only if it has the checksum Proton lists. It never runs as root.
- The panel gets counts and times. The server also keeps the IDs of the vaults, to tell if one was emptied. Only while you choose does it get the names of your vaults, which it shows and saves nowhere.

What this can't do: a server that makes copies by itself has to be able to read what it copies. Someone who takes over the whole server can use the token to read the vaults it reaches, or watch a copy being made. Give it only the vaults you need, and delete the token in Proton Pass if you ever suspect that.

### Reading a copy

The copies are in `/var/lib/cirrusux/passwords/copies`, for root only, and in every system backup. On a machine with your key, `age` and `tar`, in an empty folder you delete afterwards:

```
age -d -i identity.txt proton-pass-DATE-N-items.tar.age | tar -xf -
```

`archive.html` is a page with everything in it, attachments included: open it in a browser and type the password from `archive-password.txt`. The `vaults` folder has every item as JSON, for moving to another password manager. Passkeys are in the JSON with their private keys (seen with `pass-cli` 2.8.2), but few password managers can take them in that way. Attachments are only in the page.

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

To get a lost server back, install the system and CirrusUX again ([INSTALL.md](INSTALL.md)), fetch the newest archive from the second place, unpack it into an empty folder, and copy back what you need: `/etc/cirrusux`, `/var/lib/cirrusux`, `/var/lib/cirrusux-gateway`, `/srv/cirrusux` and, with Podman, the apps' units `/etc/containers/systemd/cirrusux-*`, all with their owners (`cp -a`). Then put back the keys that open the stored secrets, with `sudo cirrusux-setup restore-keys /restore/here` ([SECRETS.md](SECRETS.md#backups-and-a-new-server)).

Those keys are in the archive as they are, so whoever has your private key and an archive can open every secret in it. Delete the unpacked folder when you're done.

# Unix ownership in the posix driver

Status: proposal, implemented behind two options that default to off.

## Goal

A deployment where every user is a real Unix account (LDAP/Kanidm/SSSD with
`uidNumber`/`gidNumber`) wants the personal space of a user to be that user's
directory on disk, owned by them, so that Samba, SSH, a photo library or a media
server see the same files with the same owner. Today every item the driver
creates belongs to the service account.

## Options

- `use_space_owners`: items the driver creates in a space get the owner of the
  space root directory as their uid. Their gid is the group of the parent
  directory when it has the setgid bit (what the kernel does anyway), else the
  group of the space root. New personal space roots are given the
  `uid_number`/`gid_number` of their owner, when it has them (> 0).
- `adopt_existing_space_roots`: when the directory of a new space already
  exists (e.g. a home created by `pam_mkhomedir`, `kanidm_unixd_tasks` or
  `users.users.<name>.createHome`), use it as the space root instead of failing
  with "already exists", and assimilate what is in it. It is refused when the
  directory is already a space root, is not a directory, or, with
  `use_space_owners`, belongs to another uid than the owner's `uid_number`.

## Why chown and not setfsuid

The `usermapper` used by `use_space_groups` switches the fsgid of a locked OS
thread for the duration of a CS3 call. Doing the same with the fsuid was
considered and rejected:

- Not everything that creates files runs inside a CS3 call: upload
  post-processing finishes from an event handler, the async propagator, the
  watcher and the revision cleanup run in goroutines of their own, and a
  goroutine started from a scoped one is not scoped. Each would need its own
  scoping, and a missed one silently creates files as the service account.
- A goroutine pinned to its thread for a whole request, per request, and the
  error paths of a scope that must be undone (see the leaked unscope functions
  in `assimilation.go`) are easy to get wrong.
- The service still has to read and write the items it does not own (files a
  user created over SSH with mode 0600, the internal metadata), so it needs
  `CAP_DAC_OVERRIDE` and `CAP_FOWNER` anyway, on top of `CAP_SETUID` and
  `CAP_SETGID`.

Instead the driver creates items as itself, as before, and hands them over with
`lchown(2)` right after creating them and before they get their name (the
temp-name-then-link of new files, the staging-then-rename of uploads), so the
watcher never sees an item with the wrong owner. Directories created with
`mkdir -p` are handed over one by one, from the topmost one created.

## Capabilities

The service keeps running as its own user with these ambient capabilities:

| Capability          | Needed for                                                       |
| ------------------- | ---------------------------------------------------------------- |
| `CAP_CHOWN`         | handing new items over to the space owner                        |
| `CAP_FOWNER`        | `chmod`/`utimes` on items it does not own (mtimes, restores)     |
| `CAP_DAC_OVERRIDE`  | reading, writing and setting `user.oc.*` xattrs on users' items  |

`CAP_SETUID`/`CAP_SETGID` are not needed. Without `CAP_CHOWN` the driver logs
the error and the request fails, it does not fall back to leaving the item to
the service account.

## Failure modes

- The owner has no `uid_number` (0): the space root stays with the service
  account and so do its items, as without the option. With the reva LDAP user
  manager a missing `uidNumber` is mapped to the `nobody` fallback (99 by
  default), which is a valid uid: make sure every user has one.
- A space root owned by uid 0 is not handed over: items keep the service
  account as owner rather than going to root.
- `chown` fails (no capability, NFS with root squash, …): the item is removed
  again and the request fails.
- The space root changes owner on disk: new items follow the new owner,
  existing ones are left alone.

## Items created by other processes

The driver only sets the owner of what it creates. Files that a user creates
over SSH or Samba already belong to them; files a service writes into a space
(a photo library writing into `~/Photos` through a setgid group directory)
belong to that service and keep doing so. Assimilation only adds the
`user.oc.*` attributes, which needs write access (hence `CAP_DAC_OVERRIDE`),
and never changes ownership or mode.

## Layout for spaces in Unix homes

The personal space root must be a direct child of the base of
`personalspacepath_template` under `root`, and the driver keeps its internal
directories (`indexes`, `uploads`, the project spaces) under `root`. To have
`/srv/home/<user>` as personal spaces without putting `root` at `/srv`, bind
mount the homes into the storage root for the service only, e.g. with systemd
`BindPaths=/srv/home:/var/lib/opencloud/storage/users/users`, and set
`personalspacepath_template` to `users/{{.User.Username}}`. inotify watches
inodes, so changes made through `/srv/home` are seen through the bind mount.

The driver adds `.oc-nodes`, `.oc-tmp` and `.Trash` to every space root, and
assimilates dotfiles like any other file.

Deleting a personal space purges its root directory, which with this layout is
the user's home.

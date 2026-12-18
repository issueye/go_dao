Bundled Vessel images
=====================

The .img files in this directory are exported OCI images bundled by MyGo
builds. They are copied next to Vessel in the Windows and Linux packages.

stage-images.ps1 copies exported .img files here; the .img files are not
tracked by git because they are large and machine-specific. The build.bat
script stages all .img files from Vessel's artifacts directory by default.
Set VESSEL_BUNDLE_IMAGE_DIR to choose a different source directory.

#!/usr/bin/env python3
"""Builds lambda.zip from handler.py, next to this file. Run it after every change of handler.py.

The archive is the same byte for byte on every run (fixed date, fixed permissions), so that a build with no
change of the code gives no change in Git. A test in pkg/application/example/opentofu fails when the two differ.
"""
import os
import zipfile

here = os.path.dirname(os.path.abspath(__file__))
info = zipfile.ZipInfo("handler.py", date_time=(1980, 1, 1, 0, 0, 0))
info.compress_type = zipfile.ZIP_DEFLATED
info.external_attr = 0o644 << 16

with open(os.path.join(here, "handler.py"), "rb") as source, zipfile.ZipFile(os.path.join(here, "lambda.zip"), "w") as archive:
    archive.writestr(info, source.read())

print("wrote lambda.zip")

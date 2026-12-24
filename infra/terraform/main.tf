# Almacén de las sesiones de Claude Code (bht respaldar): un bucket de S3
# privado y un usuario de IAM por equipo, que solo puede tocar ese bucket.
#
# - Cada equipo escribe únicamente bajo su carpeta (<equipo>/...) y puede leer
#   las de los demás, para traer una sesión de otro equipo.
# - Ningún equipo puede borrar. Al volver a subir una sesión, S3 guarda la
#   versión anterior unos días (dias_versiones) y después la elimina sola.
# - Las llaves de acceso no se crean aquí, para que el secreto no quede en el
#   estado de Terraform: ver "siguiente" en outputs.tf.

terraform {
  required_version = ">= 1.10"
  required_providers {
    aws = { source = "hashicorp/aws", version = ">= 5.0" }
  }

  # Estado remoto, en el bucket de estados de la cuenta (un key por proyecto).
  # El repositorio es público: el nombre del bucket va en backend.hcl, que no
  # se sube (ver backend.hcl.example).  terraform init -backend-config=backend.hcl
  backend "s3" {
    key          = "blue-hour-terminal/terraform.tfstate"
    region       = "us-east-1"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region  = var.aws_region
  profile = var.aws_profile

  default_tags {
    tags = {
      Proyecto = var.proyecto
      Pipeline = var.pipeline
      Gestion  = "terraform"
    }
  }
}

data "aws_caller_identity" "actual" {}

locals {
  prefijo = "${var.proyecto}-${var.pipeline}"
  # el nombre de un bucket es único en todo AWS: lleva el número de la cuenta
  bucket = "${local.prefijo}-${data.aws_caller_identity.actual.account_id}"
}

# ---------- bucket ----------

resource "aws_s3_bucket" "sesiones" {
  bucket = local.bucket
}

resource "aws_s3_bucket_public_access_block" "sesiones" {
  bucket                  = aws_s3_bucket.sesiones.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "sesiones" {
  bucket = aws_s3_bucket.sesiones.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "sesiones" {
  bucket = aws_s3_bucket.sesiones.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Las sesiones se suben enteras cada vez (S3 no añade al final de un archivo).
# Con versiones, una subida equivocada no pisa la anterior sin remedio.
resource "aws_s3_bucket_versioning" "sesiones" {
  bucket = aws_s3_bucket.sesiones.id
  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "sesiones" {
  bucket     = aws_s3_bucket.sesiones.id
  depends_on = [aws_s3_bucket_versioning.sesiones]

  rule {
    id     = "versiones-anteriores"
    status = "Enabled"
    filter {}

    noncurrent_version_expiration {
      noncurrent_days = var.dias_versiones
    }
    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

# solo por HTTPS
data "aws_iam_policy_document" "bucket" {
  statement {
    sid       = "SoloHTTPS"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.sesiones.arn, "${aws_s3_bucket.sesiones.arn}/*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "sesiones" {
  bucket     = aws_s3_bucket.sesiones.id
  policy     = data.aws_iam_policy_document.bucket.json
  depends_on = [aws_s3_bucket_public_access_block.sesiones]
}

# ---------- un usuario por equipo ----------

resource "aws_iam_user" "equipo" {
  for_each = toset(var.equipos)
  name     = "${local.prefijo}-${each.key}"
}

data "aws_iam_policy_document" "equipo" {
  for_each = toset(var.equipos)

  statement {
    sid       = "VerElBucket"
    actions   = ["s3:ListBucket", "s3:GetBucketLocation"]
    resources = [aws_s3_bucket.sesiones.arn]
  }
  statement {
    sid       = "LeerTodasLasSesiones"
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.sesiones.arn}/*"]
  }
  statement {
    sid       = "EscribirSoloLasSuyas"
    actions   = ["s3:PutObject", "s3:AbortMultipartUpload"]
    resources = ["${aws_s3_bucket.sesiones.arn}/${each.key}/*"]
  }
}

resource "aws_iam_user_policy" "equipo" {
  for_each = toset(var.equipos)
  name     = "sesiones"
  user     = aws_iam_user.equipo[each.key].name
  policy   = data.aws_iam_policy_document.equipo[each.key].json
}

output "bucket" {
  value = aws_s3_bucket.sesiones.bucket
}

output "usuarios" {
  value = { for e, u in aws_iam_user.equipo : e => u.name }
}

output "siguiente" {
  value = <<-EOT
    Una llave por equipo. En cada equipo (con un perfil que pueda crear llaves):

      aws iam create-access-key --user-name ${local.prefijo}-<equipo>

    y guardar el resultado en ~/.aws/credentials de ese equipo:

      [bht-sesiones]
      aws_access_key_id     = ...
      aws_secret_access_key = ...

    Al dejar de usar un equipo: borrar ese bloque y la llave
    (aws iam list-access-keys / delete-access-key --user-name ${local.prefijo}-<equipo>).
  EOT
}

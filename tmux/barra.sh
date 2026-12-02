#!/bin/sh
# Dibuja la barra de pestañas como la de un terminal nativo:
#  - 3 filas de alto: relleno, etiquetas, relleno; la pestaña activa lleva una
#    línea del color de acento abajo
#  - el ancho se reparte: pocas pestañas = anchas (hasta MAX); muchas = se estrechan (hasta MIN)
#  - si en la pestaña corre Claude Code, muestra el título que pone Claude
#    (icono + nombre de la sesión) en vez del nombre de la carpeta
#  - estado del agente (lo pone agente.sh): ● ámbar = te necesita, ● verde = terminó,
#    ○ gris = trabajando
#  - botones: ⊞ trae esa pestaña a la pantalla actual (mosaico), ⊟ separa la pestaña
#    actual, × cierra. Cada botón mide 3 columnas, va separado del otro y responde
#    al clic en las 3 filas, para no acertar al de al lado.
#  - "[3]" delante del nombre indica cuántos paneles tiene la pestaña
# Las tres filas se generan aquí con el mismo ancho, así nunca se desalinean.
# Lo llaman los hooks de bht.conf al abrir/cerrar pestañas o cambiar el tamaño.
MAX=38; MIN=17
# Colores: los del tema (~/.config/bht/config.yml), que `bht estilo aplicar`
# deja en las opciones @bht_c_<rol> de tmux. Si aún no están, Aetern (el tema por defecto).
eval "$(tmux show-options -g 2>/dev/null | sed -n 's/^@bht_c_\([a-z_]*\) "\{0,1\}\(#[0-9a-fA-F]\{6\}\)"\{0,1\}$/C_\1=\2/p')"
BG_TAB=${C_fondo_alto:-#161d2a}; BG_ACT=${C_superficie:-#232d3f}; FG_TAB=${C_tenue:-#7c8993}
FG_SEP=${C_borde:-#34425a}; ACENTO=${C_acento:-#6aa6e8}; FG_ACT=${C_texto:-#c2ccd3}
FG_BTN=$FG_TAB; FG_MAS=$ACENTO
BTN_I=$BG_ACT; BTN_A=$FG_SEP                # fondo de los botones (pestaña normal / activa)
AMBAR=${C_ambar:-#d6a75e}; VERDE=${C_verde:-#86b89a}; GRIS=${C_comentario:-#56636f}
TITULO_PROPIO='^(claude|[0-9]+[.][0-9]+[.][0-9]+)$'      # programas cuyo título se muestra en la pestaña

rep() { i=0; s=''; while [ "$i" -lt "$1" ]; do s="$s$2"; i=$((i + 1)); done; printf '%s' "$s"; }

tmux list-sessions -F '#{session_id} #{session_windows}' 2>/dev/null | while read -r sid n; do
  [ "${n:-0}" -gt 0 ] || continue
  w=$(tmux display-message -p -t "$sid:" '#{window_width}')
  tab=$(( (w - 6) / n ))
  [ "$tab" -gt "$MAX" ] && tab=$MAX
  [ "$tab" -lt "$MIN" ] && tab=$MIN
  name=$(( tab - 15 ))          # 15 = "  N " + "● " + " " + " ⊞ " + " " + " × " + "│"
  tmux set-option -t "$sid" @pestana_ancho "$tab"
  cut=$(( name - 1 ))
  izq=$(( name + 7 ))           # ancho de la zona de la etiqueta (todo menos los botones)
  # texto de la pestaña: "[n] " si tiene varios paneles + título de Claude o carpeta
  texto() { printf '%s' "#{p${name}:#{=/${cut}/…:#{?#{e|>|:#{e|-|:#{window_panes},#{?#{@bht_w},#{@bht_w},0}},1},[#{e|-|:#{window_panes},#{?#{@bht_w},#{@bht_w},0}}] #{$1},#{$1}}}}"; }
  label="#{?#{m/r:${TITULO_PROPIO},#{pane_current_command}},$(texto pane_title),$(texto window_name)}"
  estado="#{?#{==:#{@agente_w},espera},#[fg=${AMBAR}]●,#{?#{==:#{@agente_w},listo},#[fg=${VERDE}]●,#{?#{==:#{@agente_w},trabajando},#[fg=${GRIS}]○, }}} "
  color_i="#{?#{==:#{@agente_w},espera},#[fg=${AMBAR}],#[fg=${FG_TAB}]}"
  dos='#{e|>=|:#{window_index},10}'            # las pestañas 10+ miden una columna más
  multi='#{e|>|:#{e|-|:#{window_panes},#{?#{@bht_w},#{@bht_w},0}},1}'
  esp="$(rep "$izq" ' ')#{?${dos}, ,}"
  lin="$(rep "$izq" '▂')#{?${dos},▂,}"
  win='#[range=window|#{window_index}]'
  r_unir='#[range=user|unir#{window_id}]'
  r_sep='#[range=user|separar]'
  r_kill='#[range=user|kill#{window_id}]'
  sep_i="#[fg=${FG_SEP}]│"
  sep_a="#[bg=${BG_TAB}]#[fg=${FG_SEP}]│"
  mas="#{?window_end_flag,#[range=user|new]#[fg=${FG_MAS}]  +  #[norange],}"
  hueco='#{?window_end_flag,#[range=user|new]     #[norange],}'

  # relleno (filas de arriba y abajo): mismas zonas de clic que la fila central
  rel_i="${win}#[bg=${BG_TAB}]${esp}#[norange]${r_unir}   #[norange] ${r_kill}   #[norange]${sep_i}${hueco}"
  rel_a="${win}#[bg=${BG_ACT}]${esp}#[norange]#{?${multi},${r_sep}   #[norange],   } ${r_kill}   #[norange]${sep_a}${hueco}"
  lin_a="${win}#[bg=${BG_ACT}]#[fg=${ACENTO}]${lin}#[norange]#{?${multi},${r_sep}▂▂▂#[norange],▂▂▂}▂${r_kill}▂▂▂#[norange]${sep_a}${hueco}"
  # fila central: etiqueta y botones
  med_i="${win}#[bg=${BG_TAB}]#[fg=${FG_TAB}]  #I ${estado}${color_i}${label} #[norange]${r_unir}#[bg=${BTN_I}]#[fg=${FG_BTN}] ⊞ #[norange]#[bg=${BG_TAB}] ${r_kill}#[bg=${BTN_I}]#[fg=${FG_BTN}] × #[norange]#[bg=${BG_TAB}]${sep_i}${mas}"
  med_a="${win}#[bg=${BG_ACT}]#[fg=${FG_ACT}]  #I ${estado}#[fg=${FG_ACT}]#[bold]${label}#[nobold] #[norange]#{?${multi},${r_sep}#[bg=${BTN_A}]#[fg=${FG_ACT}] ⊟ #[norange],   }#[bg=${BG_ACT}] ${r_kill}#[bg=${BTN_A}]#[fg=${FG_ACT}] × #[norange]${sep_a}${mas}"

  tmux set-option -t "$sid" 'status-format[0]' "#[align=left]#{W:${rel_i},${rel_a}}#[default]" \; \
       set-option -t "$sid" 'status-format[1]' "#[align=left]#{W:${med_i},${med_a}}#[default]#[align=right]#{T:status-right}" \; \
       set-option -t "$sid" 'status-format[2]' "#[align=left]#{W:${rel_i},${lin_a}}#[default]"
done
exit 0

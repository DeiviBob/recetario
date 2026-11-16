package main

// Vocabulario del seed: cocina rioplatense y paraguaya. Los pesos hacen que
// "salsa", "pollo" y "torta" estén en los nombres de decenas de miles de recetas
// públicas (el peor caso del nivel 3 de la búsqueda, ARQUITECTURA §6).

type conPeso struct {
	texto string
	peso  int
}

var platos = []conPeso{
	{"Salsa", 70}, {"Pollo", 45}, {"Torta", 60}, {"Tarta", 30}, {"Guiso", 28}, {"Empanadas", 26},
	{"Sopa", 24}, {"Milanesa", 22}, {"Ensalada", 22}, {"Pizza", 18}, {"Fideos", 18}, {"Ñoquis", 10},
	{"Ravioles", 10}, {"Lasaña", 9}, {"Canelones", 8}, {"Risotto", 7}, {"Arroz", 14}, {"Puré", 9},
	{"Tortilla", 12}, {"Budín", 10}, {"Bizcochuelo", 9}, {"Flan", 8}, {"Alfajores", 7}, {"Medialunas", 5},
	{"Pan", 12}, {"Chipa", 9}, {"Chipa guasu", 6}, {"Sopa paraguaya", 7}, {"Mbejú", 4}, {"Vori vori", 4},
	{"Pastel mandi'o", 3}, {"Locro", 6}, {"Humita", 5}, {"Carbonada", 3}, {"Estofado", 6}, {"Asado", 7},
	{"Matambre", 4}, {"Bondiola", 4}, {"Pastel de papa", 5}, {"Croquetas", 5}, {"Buñuelos", 4},
	{"Pastafrola", 5}, {"Panqueques", 6}, {"Galletitas", 7}, {"Mousse", 5}, {"Helado", 4}, {"Licuado", 4},
	{"Hamburguesas", 8}, {"Albóndigas", 6}, {"Pescado", 6}, {"Cazuela", 4}, {"Wok", 4}, {"Curry", 3},
	{"Chimichurri", 4}, {"Salsa criolla", 4}, {"Caldo", 6}, {"Crema", 4}, {"Dulce de leche", 3},
	{"Mermelada", 4}, {"Chupín", 2}, {"Kiveve", 2}, {"Bori bori", 2}, {"Cocido", 2}, {"Polenta", 5},
	{"Zapallitos rellenos", 3}, {"Berenjenas", 4}, {"Calabaza", 3}, {"Lentejas", 4}, {"Garbanzos", 3},
}

var complementos = []conPeso{
	{"de tomate", 30}, {"de pollo", 30}, {"de chocolate", 22}, {"de verduras", 18}, {"de carne", 16},
	{"de la abuela", 12}, {"casera", 14}, {"al horno", 14}, {"rápida", 10}, {"fácil", 10}, {"de calabaza", 7},
	{"de choclo", 8}, {"de jamón y queso", 8}, {"de limón", 10}, {"de manzana", 8}, {"de dulce de leche", 9},
	{"con papas", 9}, {"con arroz", 6}, {"a la napolitana", 5}, {"al verdeo", 4}, {"blanca", 6},
	{"agridulce", 4}, {"picante", 5}, {"sin gluten", 5}, {"vegana", 6}, {"light", 4}, {"integral", 5},
	{"de espinaca", 6}, {"de atún", 5}, {"de queso", 9}, {"de mandioca", 4}, {"de batata", 4},
	{"de frutilla", 5}, {"de naranja", 5}, {"de coco", 4}, {"con crema", 6}, {"a la parrilla", 4},
	{"al disco", 2}, {"paraguaya", 4}, {"criolla", 4}, {"de lentejas", 3}, {"de zapallo", 4},
}

var tags = []conPeso{
	{"salsa", 40}, {"pollo", 30}, {"torta", 30}, {"postre", 35}, {"vegetariano", 30}, {"rapido", 28},
	{"facil", 28}, {"cena", 25}, {"almuerzo", 25}, {"horno", 20}, {"pastas", 20}, {"carne", 18},
	{"tomate", 18}, {"chocolate", 16}, {"cocina-paraguaya", 14}, {"cocina-argentina", 14}, {"vegano", 12},
	{"sin-gluten", 10}, {"merienda", 15}, {"desayuno", 12}, {"invierno", 10}, {"verano", 10}, {"picante", 8},
	{"economico", 12}, {"familiar", 10}, {"fiestas", 8}, {"navidad", 6}, {"cumpleaños", 7}, {"saludable", 12},
	{"light", 8}, {"limón", 7}, {"pescado", 6}, {"mariscos", 4}, {"arroz", 8}, {"sopas", 8}, {"ensaladas", 9},
	{"panaderia", 7}, {"masas", 7}, {"guarnicion", 8}, {"parrilla", 6}, {"frito", 5}, {"al-disco", 3},
	{"olla", 6}, {"microondas", 4}, {"freidora-de-aire", 5}, {"keto", 3}, {"proteico", 4}, {"infantil", 5},
	{"aperitivo", 6}, {"picada", 5}, {"salsas", 8}, {"dulce", 10}, {"salado", 10}, {"casero", 12},
	{"tradicional", 9}, {"de-la-abuela", 6}, {"mandioca", 3}, {"choclo", 4}, {"queso", 9}, {"huevo", 7},
}

// ingrediente con unidad y rango de cantidad (para 4 porciones).
type ingrediente struct {
	nombre   string
	unidad   string // "" = sin unidad (conteo)
	min, max float64
	peso     int
}

var ingredientes = []ingrediente{
	{"Sal", "pizca", 1, 2, 60}, {"Aceite", "cucharada", 1, 4, 50}, {"Cebolla", "unidad", 1, 2, 45},
	{"Ajo", "diente", 1, 4, 40}, {"Tomate", "unidad", 2, 5, 30}, {"Huevo", "unidad", 1, 4, 30},
	{"Harina", "g", 100, 500, 28}, {"Leche", "ml", 100, 750, 25}, {"Manteca", "g", 25, 200, 22},
	{"Azúcar", "g", 50, 300, 22}, {"Pimienta", "pizca", 1, 2, 30}, {"Queso rallado", "g", 30, 150, 18},
	{"Pechuga de pollo", "unidad", 1, 3, 18}, {"Carne picada", "g", 250, 1000, 14}, {"Papa", "unidad", 2, 6, 18},
	{"Zanahoria", "unidad", 1, 3, 16}, {"Morrón", "unidad", 1, 2, 14}, {"Arroz", "taza", 1, 3, 12},
	{"Fideos", "g", 250, 500, 10}, {"Crema de leche", "ml", 100, 400, 12}, {"Chocolate", "g", 100, 300, 10},
	{"Limón", "unidad", 1, 2, 10}, {"Perejil", "cucharada", 1, 3, 12}, {"Orégano", "cucharadita", 1, 2, 12},
	{"Pimentón", "cucharadita", 1, 2, 10}, {"Comino", "cucharadita", 1, 2, 6}, {"Caldo de verduras", "ml", 250, 1000, 8},
	{"Choclo", "lata", 1, 2, 6}, {"Calabaza", "g", 300, 1000, 6}, {"Mandioca", "g", 300, 1000, 4},
	{"Queso paraguay", "g", 200, 500, 4}, {"Harina de maíz", "g", 200, 500, 5}, {"Polvo de hornear", "cucharadita", 1, 3, 10},
	{"Vainilla", "cucharadita", 1, 2, 8}, {"Dulce de leche", "g", 200, 500, 6}, {"Espinaca", "atado", 1, 2, 6},
	{"Jamón", "g", 100, 300, 6}, {"Queso cremoso", "g", 150, 400, 8}, {"Atún", "lata", 1, 2, 4},
	{"Lentejas", "g", 250, 500, 3}, {"Vino blanco", "ml", 100, 250, 4}, {"Laurel", "hoja", 1, 3, 6},
	{"Puerro", "unidad", 1, 2, 4}, {"Batata", "unidad", 1, 3, 4}, {"Manzana", "unidad", 1, 4, 5},
	{"Frutilla", "g", 200, 500, 3}, {"Coco rallado", "g", 50, 150, 3}, {"Naranja", "unidad", 1, 3, 4},
	{"Levadura", "sobre", 1, 2, 5}, {"Mostaza", "cucharada", 1, 2, 4}, {"Mayonesa", "cucharada", 2, 4, 4},
	{"Ají molido", "cucharadita", 1, 2, 4}, {"Cebolla de verdeo", "unidad", 1, 2, 5},
}

var nombresPersonas = []string{
	"maria", "juan", "ana", "jose", "laura", "carlos", "sofia", "diego", "lucia", "pablo", "valentina", "martin",
	"camila", "javier", "florencia", "nicolas", "agustina", "matias", "paula", "federico", "romina", "gustavo",
	"carolina", "sebastian", "natalia", "fernando", "julieta", "alejandro", "gabriela", "marcelo", "claudia",
	"ricardo", "silvia", "hernan", "veronica", "gonzalo", "mariana", "leandro", "cecilia", "ezequiel", "lorena",
	"rodrigo", "patricia", "emiliano", "andrea", "ramon", "liz", "derlis", "nelson", "fatima", "osvaldo",
	"mirta", "hugo", "graciela", "victor", "rosa", "alberto", "norma", "luis", "elena", "david",
}

var apellidos = []string{
	"gonzalez", "rodriguez", "gomez", "fernandez", "lopez", "diaz", "martinez", "perez", "garcia", "sanchez",
	"romero", "sosa", "alvarez", "torres", "ruiz", "ramirez", "flores", "acosta", "benitez", "medina",
	"herrera", "suarez", "aguirre", "gimenez", "gutierrez", "pereyra", "rojas", "molina", "castro", "ortiz",
	"silva", "nunez", "luna", "juarez", "cabrera", "rios", "ferreira", "godoy", "morales", "dominguez",
	"villalba", "cardozo", "ayala", "duarte", "franco", "ojeda", "vera", "caceres", "galeano", "insfran",
}

var pasos = []string{
	"Picar la %s bien chiquita y reservar.",
	"Calentar el aceite en una olla y dorar la %s a fuego medio.",
	"Agregar el %s y cocinar 10 minutos revolviendo.",
	"Mezclar todo en un bol hasta integrar.",
	"Salpimentar a gusto y probar.",
	"Llevar al horno precalentado a 180 °C por 35 minutos.",
	"Dejar reposar 15 minutos antes de servir.",
	"Batir los huevos con el azúcar hasta que estén espumosos.",
	"Incorporar la harina de a poco, con movimientos envolventes.",
	"Cocinar a fuego bajo hasta que espese.",
	"Servir caliente con perejil picado.",
	"Enmantecar y enharinar un molde de 24 cm.",
}

var observaciones = []string{
	"Se puede freezar hasta 3 meses.",
	"Queda mejor de un día para el otro.",
	"Si no tenés crema, usá leche.",
	"Ideal para acompañar con arroz blanco.",
	"Receta que me pasó mi abuela.",
	"Para la versión vegana, reemplazar la manteca por aceite.",
}

// recetasBase son las que muchas otras usan ([[id|texto]]): las primeras del
// seed, públicas. La primera la usan decenas de miles (ContarUsadaEn).
var recetasBase = []string{
	"Caldo base de verduras", "Masa para empanadas", "Salsa bechamel", "Masa de pizza", "Caldo de pollo",
	"Salsa de tomate básica", "Masa para tartas", "Dulce de leche casero", "Masa quebrada", "Chimichurri clásico",
}
